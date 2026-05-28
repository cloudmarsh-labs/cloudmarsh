package service

import "testing"

func TestExtractTaskConsoleIntentJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "raw json",
			input: `{"intent":"metadata_refresh","entity":"sample-mysql-users","entityType":"source"}`,
			want:  `{"intent":"metadata_refresh","entity":"sample-mysql-users","entityType":"source"}`,
		},
		{
			name: "json fence",
			input: "```json\n" +
				`{"intent":"sql_check","entity":"users_sync","entityType":"job"}` +
				"\n```",
			want: `{"intent":"sql_check","entity":"users_sync","entityType":"job"}`,
		},
		{
			name: "text around json",
			input: "下面是结果：" +
				`{"intent":"source_test","entity":"clickhouse-prod","entityType":"source"}` +
				"请处理",
			want: `{"intent":"source_test","entity":"clickhouse-prod","entityType":"source"}`,
		},
		{
			name:    "missing json object",
			input:   "unsupported",
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := extractTaskConsoleIntentJSON(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
			if got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}
