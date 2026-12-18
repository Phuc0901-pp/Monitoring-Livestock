package engine

import (
	"math"
	"time"

	"livestock-monitor/internal/domain"
)

const (
	tagOfflineThreshold     = 2 * time.Hour
	gatewayOfflineThreshold = 10 * time.Minute
	tagCriticalBatteryPct   = 10.0
	tagLowBatteryPct        = 20.0
	tagWeakRSSIDbm          = -85.0
	gatewayMinSupplyV       = 10.5
	gatewayMinBatteryV      = 3.3
)

// EvaluateTagHealth diagnoses Active Tag health based on operational state,
// last-seen staleness, battery percentage, and RSSI signal strength.
// Healthy tags return ("", "OK").
func EvaluateTagHealth(state domain.ActiveTagState, batteryPct float64, rssiDbm float64, lastSeenAt, now time.Time) (domain.AlertSeverity, string) {
	if state == domain.TagStateOffAnimal {
		return domain.SeverityP1, "Active Tag off animal"
	}
	if state == domain.TagStateOffline || now.Sub(lastSeenAt) > tagOfflineThreshold {
		return domain.SeverityP1, "Tag offline > 2h"
	}
	if batteryPct < tagCriticalBatteryPct {
		return domain.SeverityP1, "Critical low battery <10%"
	}
	if batteryPct < tagLowBatteryPct {
		return domain.SeverityP2, "Low battery <20%"
	}
	if rssiDbm < tagWeakRSSIDbm {
		return domain.SeverityP3, "Weak RSSI <-85 dBm"
	}
	if state == domain.TagStateWarranty || state == domain.TagStateNotPaired {
		return domain.SeverityP3, string(state)
	}
	if state != domain.TagStateOK {
		return domain.SeverityP3, "Unknown tag state"
	}
	return "", "OK"
}

// EvaluateGatewayHealth diagnoses Farm Network Gateway health from online status,
// last-seen staleness, supply voltage, and backup battery voltage.
// Healthy gateways return ("", "OK").
func EvaluateGatewayHealth(online bool, supplyV, batteryV float64, lastSeenAt, now time.Time) (domain.AlertSeverity, string) {
	if !online || now.Sub(lastSeenAt) > gatewayOfflineThreshold {
		return domain.SeverityP0, "Gateway offline"
	}
	if supplyV > 0 && supplyV < gatewayMinSupplyV {
		return domain.SeverityP1, "Low supply voltage"
	}
	if batteryV > 0 && batteryV < gatewayMinBatteryV {
		return domain.SeverityP2, "Low backup battery"
	}
	return "", "OK"
}

func roundTo2Decimals(v float64) float64 {
	return math.Round(v*100) / 100
}

// CalculateDeviceUptimePct computes device uptime percentage clamped to [0, 100]
// and rounded to 2 decimal places.
func CalculateDeviceUptimePct(onlineMinutes, totalMinutes float64) float64 {
	if math.IsNaN(onlineMinutes) || math.IsNaN(totalMinutes) || totalMinutes <= 0 {
		return 0
	}
	pct := (onlineMinutes / totalMinutes) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return roundTo2Decimals(pct)
}

// CalculateMTTRHours calculates Mean Time To Resolve in hours rounded to 2
// decimal places, returning 0 if resolvedAt precedes openedAt.
func CalculateMTTRHours(openedAt, resolvedAt time.Time) float64 {
	if resolvedAt.Before(openedAt) {
		return 0
	}
	return roundTo2Decimals(resolvedAt.Sub(openedAt).Hours())
}
