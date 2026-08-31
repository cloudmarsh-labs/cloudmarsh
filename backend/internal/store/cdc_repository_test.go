package store

import "testing"

func TestSelectCDCServerIDRange(t *testing.T) {
	tests := []struct {
		name        string
		requested   string
		parallelism int
		reserved    []cdcServerIDRange
		want        cdcServerIDRange
		wantErr     bool
	}{
		{
			name:     "automatic allocation keeps existing sequence",
			reserved: []cdcServerIDRange{{start: 5400, end: 5499}},
			want:     cdcServerIDRange{start: 5500, end: 5599},
		},
		{
			name:        "manual single id",
			requested:   "6200",
			parallelism: 1,
			want:        cdcServerIDRange{start: 6200, end: 6200},
		},
		{
			name:        "manual range",
			requested:   "6200-6299",
			parallelism: 4,
			want:        cdcServerIDRange{start: 6200, end: 6299},
		},
		{
			name:      "overlap",
			requested: "6250-6350",
			reserved:  []cdcServerIDRange{{start: 6200, end: 6299}},
			wantErr:   true,
		},
		{
			name:        "range smaller than parallelism",
			requested:   "6200-6201",
			parallelism: 3,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectCDCServerIDRange(tt.requested, tt.parallelism, tt.reserved)
			if (err != nil) != tt.wantErr {
				t.Fatalf("selectCDCServerIDRange() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Fatalf("selectCDCServerIDRange() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
