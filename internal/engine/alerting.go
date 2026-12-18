package engine

import (
	"fmt"
	"strings"
	"time"

	"livestock-monitor/internal/domain"
)

const (
	criticalHealthIndexThreshold = 30
	lowTagBatteryThreshold       = 15.0
)

// CorrelateCrossPillarPriority combines reproduction, health, tag, and gateway
// signals into a single prioritized AlertSeverity tier.
func CorrelateCrossPillarPriority(heat *domain.HeatEvent, health *domain.HealthAlert, tag *domain.ActiveTag, gatewayOnline bool) domain.AlertSeverity {
	if !gatewayOnline {
		return domain.SeverityP0
	}

	tagDisrupted := tag != nil && (tag.State == domain.TagStateOffAnimal || tag.State == domain.TagStateOffline)
	criticalHeat := heat != nil && heat.Urgency == domain.HeatUrgencyCritical
	severeHealthIndex := health != nil && health.HealthIndexPct < criticalHealthIndexThreshold

	if tagDisrupted && (criticalHeat || severeHealthIndex) {
		return domain.SeverityP0
	}
	if criticalHeat {
		return domain.SeverityP1
	}
	if health != nil && (health.Severity == domain.SeverityP0 || health.Severity == domain.SeverityP1) {
		return domain.SeverityP1
	}
	if tag != nil && (tagDisrupted || tag.BatteryPct < lowTagBatteryThreshold) {
		return domain.SeverityP2
	}
	return domain.SeverityP3
}

type farmGatewayStatus struct {
	farmID     string
	anyOnline  bool
	count      int
	sampleGW   domain.Gateway
	latestSeen time.Time
}

func isOfflineDeviceAlert(a domain.CorrelatedAlert) bool {
	if a.Category != domain.CategoryDevice {
		return false
	}
	return strings.Contains(strings.ToLower(a.Title), "offline") ||
		strings.Contains(strings.ToLower(a.Description), "offline")
}

// SuppressByGatewayRootCause suppresses individual DEVICE_TAG Offline alerts
// for any farm where all configured gateways are offline, and attributes the
// suppressed count to that farm's GATEWAY alert (creating one if missing).
func SuppressByGatewayRootCause(gateways []domain.Gateway, alerts []domain.CorrelatedAlert) []domain.CorrelatedAlert {
	farmOrder := make([]string, 0)
	farmStats := make(map[string]*farmGatewayStatus)

	for _, gw := range gateways {
		st, exists := farmStats[gw.FarmID]
		if !exists {
			st = &farmGatewayStatus{
				farmID:     gw.FarmID,
				sampleGW:   gw,
				latestSeen: gw.LastSeenAt,
			}
			farmStats[gw.FarmID] = st
			farmOrder = append(farmOrder, gw.FarmID)
		}
		st.count++
		if gw.Online {
			st.anyOnline = true
		}
		if gw.LastSeenAt.After(st.latestSeen) {
			st.latestSeen = gw.LastSeenAt
		}
	}

	allOfflineFarms := make(map[string]bool)
	for _, farmID := range farmOrder {
		st := farmStats[farmID]
		if st.count > 0 && !st.anyOnline {
			allOfflineFarms[farmID] = true
		}
	}

	suppressedByFarm := make(map[string]int)
	gatewayAlertIdxByFarm := make(map[string]int)
	result := make([]domain.CorrelatedAlert, 0, len(alerts))

	for _, alert := range alerts {
		if allOfflineFarms[alert.FarmID] && isOfflineDeviceAlert(alert) {
			suppressedByFarm[alert.FarmID]++
			continue
		}
		if alert.Category == domain.CategoryGateway {
			if _, seen := gatewayAlertIdxByFarm[alert.FarmID]; !seen {
				gatewayAlertIdxByFarm[alert.FarmID] = len(result)
			}
		}
		result = append(result, alert)
	}

	for _, farmID := range farmOrder {
		suppressed := suppressedByFarm[farmID]
		if suppressed == 0 {
			continue
		}
		if idx, exists := gatewayAlertIdxByFarm[farmID]; exists {
			result[idx].SuppressedCount += suppressed
			continue
		}
		st := farmStats[farmID]
		result = append(result, domain.CorrelatedAlert{
			ID:              fmt.Sprintf("gw-root-cause-%s", farmID),
			TenantID:        st.sampleGW.TenantID,
			FarmID:          farmID,
			FarmName:        st.sampleGW.FarmName,
			Category:        domain.CategoryGateway,
			Severity:        domain.SeverityP0,
			Title:           "All gateways offline",
			Description:     fmt.Sprintf("All %d farm gateway(s) offline; suppressed %d tag offline alert(s)", st.count, suppressed),
			EntityID:        st.sampleGW.ID,
			SuppressedCount: suppressed,
			CreatedAt:       st.latestSeen,
		})
	}

	return result
}

// ShouldThrottleAlert returns false if lastSentAt is nil or at least cooldown
// duration has elapsed since lastSentAt, and true otherwise.
func ShouldThrottleAlert(lastSentAt *time.Time, cooldown time.Duration, now time.Time) bool {
	if lastSentAt == nil {
		return false
	}
	return now.Sub(*lastSentAt) < cooldown
}
