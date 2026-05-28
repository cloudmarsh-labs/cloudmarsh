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
