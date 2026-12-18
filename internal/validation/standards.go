// Package validation provides strict international-standard validators for
// ISO 11784/11785 animal EIDs, ISO 8601 UTC timestamps, and normalized
// device telemetry ingestion payloads.
package validation

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"livestock-monitor/internal/domain"
)

const (
	// iso11784EIDLength is the exact character length of a standard 15-digit EID.
	iso11784EIDLength = 15

	minBatteryPct   = 0.0
	maxBatteryPct   = 100.0
	minRSSIDbm      = -120.0
	maxRSSIDbm      = 0.0
	minTemperatureC = -10.0
	maxTemperatureC = 60.0
	minVoltageV     = 0.0
	maxVoltageV     = 30.0
)

var validTagStates = map[domain.ActiveTagState]struct{}{
	domain.TagStateOK:        {},
	domain.TagStateOffline:   {},
	domain.TagStateNotPaired: {},
	domain.TagStateOffAnimal: {},
	domain.TagStateWarranty:  {},
}

// ValidateISO11784EID validates a strict 15-digit numeric ISO 11784/11785 EID.
// No letters, spaces, or hyphens are permitted, and the 3-digit country code
// prefix must be in the range 001..999.
func ValidateISO11784EID(eid string) error {
	if len(eid) != iso11784EIDLength {
		return fmt.Errorf("invalid ISO 11784 EID length: got %d, want %d", len(eid), iso11784EIDLength)
	}
	for i := 0; i < len(eid); i++ {
		if eid[i] < '0' || eid[i] > '9' {
			return fmt.Errorf("invalid ISO 11784 EID character at index %d: must be ASCII digit 0-9", i)
		}
	}
	if eid[:3] == "000" {
		return fmt.Errorf("invalid ISO 11784 EID country code %q: must be between 001 and 999", eid[:3])
	}
	return nil
}

// ValidateISO8601UTC parses a strict RFC3339/ISO 8601 timestamp string and
// normalizes the resulting time.Time to UTC.
func ValidateISO8601UTC(ts string) (time.Time, error) {
	if strings.TrimSpace(ts) == "" {
		return time.Time{}, errors.New("timestamp must not be empty")
	}
	// Reject lowercase 't' or 'z' if strict uppercase ISO 8601 / RFC3339 is expected;
	// time.RFC3339Nano already requires 'T' and valid offset ('Z' or ±HH:MM).
	parsed, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid ISO 8601 UTC timestamp %q: %w", ts, err)
	}
	return parsed.UTC(), nil
}

// ValidateTelemetryBounds verifies required identifiers, timestamp formatting,
// optional ISO 11784 AnimalEID, physical sensor bounds, and ActiveTagState.
func ValidateTelemetryBounds(p domain.TelemetryIngestPayload) error {
	if strings.TrimSpace(p.SchemaVersion) == "" {
		return errors.New("schema_version is required")
	}
	if strings.TrimSpace(p.TenantID) == "" {
		return errors.New("tenant_id is required")
	}
	if strings.TrimSpace(p.FarmID) == "" {
		return errors.New("farm_id is required")
	}
	if strings.TrimSpace(p.DeviceID) == "" {
		return errors.New("device_id is required")
	}
	if _, err := ValidateISO8601UTC(p.TimestampUTC); err != nil {
		return fmt.Errorf("timestamp_utc: %w", err)
	}
	if p.AnimalEID != "" {
		if err := ValidateISO11784EID(p.AnimalEID); err != nil {
			return fmt.Errorf("animal_eid: %w", err)
		}
	}
	if !(p.BatteryPct >= minBatteryPct && p.BatteryPct <= maxBatteryPct) {
		return fmt.Errorf("battery_pct %v out of range [0, 100]", p.BatteryPct)
	}
	if !(p.RSSIDbm >= minRSSIDbm && p.RSSIDbm <= maxRSSIDbm) {
		return fmt.Errorf("rssi_dbm %v out of range [-120, 0]", p.RSSIDbm)
	}
	if !(p.TemperatureC >= minTemperatureC && p.TemperatureC <= maxTemperatureC) {
		return fmt.Errorf("temperature_c %v out of range [-10, 60]", p.TemperatureC)
	}
	if p.VoltageV != nil {
		if !(*p.VoltageV >= minVoltageV && *p.VoltageV <= maxVoltageV) {
			return fmt.Errorf("voltage_v %v out of range [0, 30]", *p.VoltageV)
		}
	}
	if _, ok := validTagStates[p.TagState]; !ok {
		return fmt.Errorf("invalid tag_state %q", p.TagState)
	}
	return nil
}
