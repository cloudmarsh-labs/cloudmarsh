package service

import "testing"

func TestExplicitSourceID(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "plain source id",
			input: "src-1778675310838730877",
			want:  "src-1778675310838730877",
		},
		{
			name:  "source id with chinese suffix",
			input: "src-1778675310838730877这个数据源",
			want:  "src-1778675310838730877",
		},
		{
			name:  "source id in sentence",
			input: "选择 src-1778675310838730877 这个数据源",
			want:  "src-1778675310838730877",
		},
		{
			name:  "no source id",
			input: "lakehouse-ck",
			want:  "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := explicitSourceID(test.input); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestTableLookupTokens(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "ck table without space",
			input: "帮我刷新一下ck表ads_traffic_data_prov_max_day_mf",
			want:  []string{"ads_traffic_data_prov_max_day_mf"},
		},
		{
			name:  "ck database table path without space",
			input: "帮我刷新一下ckbusiness_data_agg.ads_traffic_data_prov_max_day_mf_local",
			want: []string{
				"business_data_agg.ads_traffic_data_prov_max_day_mf_local",
				"ads_traffic_data_prov_max_day_mf_local",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := tableLookupTokens(test.input)
			for _, want := range test.want {
				if _, ok := got[want]; !ok {
					t.Fatalf("missing token %q in %#v", want, got)
				}
			}
		})
	}
}

func TestMentionsClickHouse(t *testing.T) {
	tests := []string{
		"刷新 ck 表 ads_traffic_data_prov_max_day_mf",
		"刷新ck表ads_traffic_data_prov_max_day_mf",
		"刷新 ckbusiness_data_agg.ads_traffic_data_prov_max_day_mf_local",
		"刷新 clickhouse 表",
	}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			if !mentionsClickHouse(input) {
				t.Fatalf("expected %q to mention ClickHouse", input)
			}
		})
	}
}
