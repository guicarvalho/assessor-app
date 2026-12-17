package brazildate

import (
	"time"
	_ "time/tzdata"
)

var location = func() *time.Location {
	l, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return l
}()

func At(t time.Time) time.Time { return t.In(location) }
func Now() time.Time           { return At(time.Now()) }
