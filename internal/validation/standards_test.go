package validation

import (
	"math"
	"testing"
	"time"

	"livestock-monitor/internal/domain"
)

func TestValidateISO11784EID(t *testing.T) {
	tests := []struct {
		name    string
		eid     string
		wantErr bool
	}{
		{name: "valid country code 001", eid: "001000000000001", wantErr: false},
		{name: "valid country code 704 Vietnam", eid: "704000123456789", wantErr: false},
		{name: "valid country code 982 ICAR manufacturer", eid: "982000123456789", wantErr: false},
		{name: "valid country code 999 upper boundary", eid: "999999999999999", wantErr: false},
		{name: "empty string", eid: "", wantErr: true},
		{name: "too short 14 digits", eid: "70400012345678", wantErr: true},
		{name: "too long 16 digits", eid: "7040001234567890", wantErr: true},
		{name: "contains hyphen", eid: "704-00012345678", wantErr: true},
		{name: "contains space", eid: "704 00012345678", wantErr: true},
		{name: "contains letter", eid: "704A00123456789", wantErr: true},
		{name: "contains leading space", eid: " 70400012345678", wantErr: true},
		{name: "unicode non-ASCII digit", eid: "70400012345678٠", wantErr: true},
		{name: "country code 000 invalid", eid: "000000123456789", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateISO11784EID(tc.eid)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateISO11784EID(%q) error = %v, wantErr = %v", tc.eid, err, tc.wantErr)
			}
		})
	}
}

func TestValidateISO8601UTC(t *testing.T) {
	tests := []struct {
		name     string
		ts       string
		wantTime time.Time
		wantErr  bool
	}{
		{
			name:     "valid Z timestamp",
			ts:       "2026-12-18T05:13:29Z",
			wantTime: time.Date(2026, 12, 18, 5, 13, 29, 0, time.UTC),
			wantErr:  false,
		},
		{
			name:     "valid fractional Z timestamp",
			ts:       "2026-12-18T05:13:29.123456Z",
			wantTime: time.Date(2026, 12, 18, 5, 13, 29, 123456000, time.UTC),
			wantErr:  false,
		},
		{
			name:     "valid +00:00 offset",
			ts:       "2026-12-18T05:13:29+00:00",
			wantTime: time.Date(2026, 12, 18, 5, 13, 29, 0, time.UTC),
			wantErr:  false,
		},
		{
			name:     "valid positive offset converted to UTC",
			ts:       "2026-12-18T12:13:29+07:00",
			wantTime: time.Date(2026, 12, 18, 5, 13, 29, 0, time.UTC),
			wantErr:  false,
		},
		{
			name:     "valid negative offset converted to UTC",
			ts:       "2026-12-18T00:13:29-05:00",
			wantTime: time.Date(2026, 12, 18, 5, 13, 29, 0, time.UTC),
			wantErr:  false,
		},
		{
			name:    "empty string",
			ts:      "",
			wantErr: true,
		},
		{
			name:    "whitespace only",
			ts:      "   ",
			wantErr: true,
		},
		{
			name:    "missing timezone offset",
			ts:      "2026-12-18T05:13:29",
			wantErr: true,
		},
		{
			name:    "space separator instead of T",
			ts:      "2026-12-18 05:13:29Z",
			wantErr: true,
		},
		{
			name:    "date only",
			ts:      "2026-12-18",
			wantErr: true,
		},
		{
			name:    "invalid month",
			ts:      "2026-13-18T05:13:29Z",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateISO8601UTC(tc.ts)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateISO8601UTC(%q) error = %v, wantErr = %v", tc.ts, err, tc.wantErr)
			}
			if !tc.wantErr {
				if !got.Equal(tc.wantTime) {
					t.Fatalf("ValidateISO8601UTC(%q) = %v, want %v", tc.ts, got, tc.wantTime)
				}
				if got.Location() != time.UTC {
					t.Fatalf("ValidateISO8601UTC(%q) location = %v, want UTC", tc.ts, got.Location())
				}
			}
		})
	}
}

func ptrFloat(v float64) *float64 {
	return &v
}

func validTelemetryPayload() domain.TelemetryIngestPayload {
	return domain.TelemetryIngestPayload{
		SchemaVersion: domain.SchemaVersion,
		TenantID:      "tenant-001",
		FarmID:        "farm-001",
		DeviceID:      "tag-1001",
		AnimalEID:     "704000123456789",
		TimestampUTC:  "2026-12-18T05:13:29Z",
		BatteryPct:    85.5,
		RSSIDbm:       -68.0,
		TemperatureC:  38.6,
		VoltageV:      ptrFloat(12.4),
		TagState:      domain.TagStateOK,
	}
}

func TestValidateTelemetryBounds(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(p *domain.TelemetryIngestPayload)
		wantErr bool
	}{
		{
			name:    "valid full payload",
			mutate:  func(p *domain.TelemetryIngestPayload) {},
			wantErr: false,
		},
		{
			name: "valid without optional AnimalEID and VoltageV",
			mutate: func(p *domain.TelemetryIngestPayload) {
				p.AnimalEID = ""
				p.VoltageV = nil
			},
			wantErr: false,
		},
		{
			name: "valid lower boundary values",
			mutate: func(p *domain.TelemetryIngestPayload) {
				p.BatteryPct = 0
				p.RSSIDbm = -120
				p.TemperatureC = -10
				p.VoltageV = ptrFloat(0)
				p.TagState = domain.TagStateOffline
			},
			wantErr: false,
		},
		{
			name: "valid upper boundary values",
			mutate: func(p *domain.TelemetryIngestPayload) {
				p.BatteryPct = 100
				p.RSSIDbm = 0
				p.TemperatureC = 60
				p.VoltageV = ptrFloat(30)
				p.TagState = domain.TagStateOffAnimal
			},
			wantErr: false,
		},
		{
			name: "valid NotPaired state",
			mutate: func(p *domain.TelemetryIngestPayload) {
				p.TagState = domain.TagStateNotPaired
			},
			wantErr: false,
		},
		{
			name: "valid Warranty state",
			mutate: func(p *domain.TelemetryIngestPayload) {
				p.TagState = domain.TagStateWarranty
			},
			wantErr: false,
		},
		{
			name:    "missing SchemaVersion",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.SchemaVersion = "" },
			wantErr: true,
		},
		{
			name:    "whitespace SchemaVersion",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.SchemaVersion = "   " },
			wantErr: true,
		},
		{
			name:    "missing TenantID",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.TenantID = "" },
			wantErr: true,
		},
		{
			name:    "missing FarmID",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.FarmID = "" },
			wantErr: true,
		},
		{
			name:    "missing DeviceID",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.DeviceID = "" },
			wantErr: true,
		},
		{
			name:    "invalid TimestampUTC",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.TimestampUTC = "invalid" },
			wantErr: true,
		},
		{
			name:    "invalid optional AnimalEID",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.AnimalEID = "000123456789012" },
			wantErr: true,
		},
		{
			name:    "BatteryPct below 0",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.BatteryPct = -0.1 },
			wantErr: true,
		},
		{
			name:    "BatteryPct above 100",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.BatteryPct = 100.1 },
			wantErr: true,
		},
		{
			name:    "BatteryPct NaN",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.BatteryPct = math.NaN() },
			wantErr: true,
		},
		{
			name:    "RSSIDbm below -120",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.RSSIDbm = -120.1 },
			wantErr: true,
		},
		{
			name:    "RSSIDbm above 0",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.RSSIDbm = 0.1 },
			wantErr: true,
		},
		{
			name:    "RSSIDbm NaN",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.RSSIDbm = math.NaN() },
			wantErr: true,
		},
		{
			name:    "TemperatureC below -10",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.TemperatureC = -10.1 },
			wantErr: true,
		},
		{
			name:    "TemperatureC above 60",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.TemperatureC = 60.1 },
			wantErr: true,
		},
		{
			name:    "TemperatureC NaN",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.TemperatureC = math.NaN() },
			wantErr: true,
		},
		{
			name:    "VoltageV below 0",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.VoltageV = ptrFloat(-0.01) },
			wantErr: true,
		},
		{
			name:    "VoltageV above 30",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.VoltageV = ptrFloat(30.01) },
			wantErr: true,
		},
		{
			name:    "VoltageV NaN",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.VoltageV = ptrFloat(math.NaN()) },
			wantErr: true,
		},
		{
			name:    "invalid TagState",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.TagState = domain.ActiveTagState("UNKNOWN") },
			wantErr: true,
		},
		{
			name:    "empty TagState",
			mutate:  func(p *domain.TelemetryIngestPayload) { p.TagState = "" },
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			payload := validTelemetryPayload()
			tc.mutate(&payload)
			err := ValidateTelemetryBounds(payload)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateTelemetryBounds() error = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}
