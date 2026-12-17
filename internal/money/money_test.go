package money

import "testing"

func TestConvert(t *testing.T) {
	for _, tt := range []struct{ value, rate, want string }{{"100", "5.10", "510.00"}, {"0.005", "1", "0.01"}, {"-0.005", "1", "-0.01"}, {"0.004", "1", "0.00"}} {
		got, err := Convert(tt.value, tt.rate)
		if err != nil || got != tt.want {
			t.Errorf("%s * %s: %s %v", tt.value, tt.rate, got, err)
		}
	}
}
