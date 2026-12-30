package module_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
)

type call struct {
	Arg string
	At  time.Duration
}

func TestDebounce(t *testing.T) {
	t.Parallel()
	type step struct {
		at     time.Duration
		call   string
		cancel bool
		run    bool
	}
	tests := []struct {
		name       string
		resetTimer bool
		steps      []step
		want       []call
	}{
		{"once after the timeout", false, []step{{call: "a"}}, []call{{"a", time.Second}}},
		{
			"keeps the first timer and the last argument", false,
			[]step{{call: "a"}, {at: 600 * time.Millisecond, call: "b"}},
			[]call{{"b", time.Second}},
		},
		{
			"restarts the timer", true,
			[]step{{call: "a"}, {at: 600 * time.Millisecond, call: "b"}},
			[]call{{"b", 1600 * time.Millisecond}},
		},
		{"cancel", false, []step{{call: "a"}, {cancel: true}}, nil},
		{
			"run calls at once and only once", false,
			[]step{{call: "a"}, {at: 100 * time.Millisecond, run: true}},
			[]call{{"a", 100 * time.Millisecond}},
		},
		{"run with nothing pending", false, []step{{run: true}}, nil},
		{
			"usable again after firing", false,
			[]step{{call: "a"}, {at: 2 * time.Second, call: "b"}},
			[]call{{"a", time.Second}, {"b", 3 * time.Second}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				var got []call
				debounced := module.Debounce(func(arg string) {
					got = append(got, call{arg, time.Since(start)})
				}, time.Second, tt.resetTimer)

				for _, s := range tt.steps {
					<-time.After(s.at - time.Since(start))
					synctest.Wait()
					switch {
					case s.cancel:
						debounced.Cancel()
					case s.run:
						debounced.Run()
					default:
						debounced.Call(s.call)
					}
				}
				<-time.After(time.Minute)
				synctest.Wait()

				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("calls (-want +got):\n%s", diff)
				}
			})
		})
	}
}
