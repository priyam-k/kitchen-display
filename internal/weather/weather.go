// Package weather fetches a small forecast from Open-Meteo (no API key).
package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const defaultBaseURL = "https://api.open-meteo.com/v1/forecast"

// Report is what the display renders. Conditions are already reduced to a
// label and an icon name so the display needs no weather knowledge.
type Report struct {
	Units     string    `json:"units"` // "°F" or "°C"
	Current   Current   `json:"current"`
	Days      []Day     `json:"days"` // today first
	FetchedAt time.Time `json:"fetchedAt"`
}

type Current struct {
	Temp      float64 `json:"temp"`
	FeelsLike float64 `json:"feelsLike"`
	Label     string  `json:"label"`
	Icon      string  `json:"icon"`
}

type Day struct {
	Date   string  `json:"date"` // YYYY-MM-DD, local to the forecast location
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Precip *int    `json:"precip"` // max precipitation probability in %, if known
	Label  string  `json:"label"`
	Icon   string  `json:"icon"`
}

type Client struct {
	Lat, Lon float64
	Imperial bool
	Days     int          // forecast days including today; default 4
	BaseURL  string       // override for tests
	HTTP     *http.Client // default: 10s timeout
}

type apiResponse struct {
	Current struct {
		Temp      float64 `json:"temperature_2m"`
		FeelsLike float64 `json:"apparent_temperature"`
		Code      int     `json:"weather_code"`
		IsDay     int     `json:"is_day"`
	} `json:"current"`
	Daily struct {
		Time   []string   `json:"time"`
		Code   []int      `json:"weather_code"`
		Max    []float64  `json:"temperature_2m_max"`
		Min    []float64  `json:"temperature_2m_min"`
		Precip []*float64 `json:"precipitation_probability_max"`
	} `json:"daily"`
}

func (c *Client) Fetch(ctx context.Context) (*Report, error) {
	days := c.Days
	if days <= 0 {
		days = 4
	}
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(c.Lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(c.Lon, 'f', 4, 64))
	q.Set("current", "temperature_2m,apparent_temperature,weather_code,is_day")
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max")
	q.Set("timezone", "auto")
	q.Set("forecast_days", strconv.Itoa(days))
	units := "°C"
	if c.Imperial {
		q.Set("temperature_unit", "fahrenheit")
		units = "°F"
	}
	base := c.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open-meteo: %s", resp.Status)
	}
	var api apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&api); err != nil {
		return nil, fmt.Errorf("open-meteo: decode: %w", err)
	}
	d := api.Daily
	n := len(d.Time)
	if len(d.Code) != n || len(d.Max) != n || len(d.Min) != n {
		return nil, fmt.Errorf("open-meteo: daily arrays have mismatched lengths")
	}

	r := &Report{Units: units, FetchedAt: time.Now().UTC()}
	label, icon := describe(api.Current.Code, api.Current.IsDay == 1)
	r.Current = Current{Temp: api.Current.Temp, FeelsLike: api.Current.FeelsLike, Label: label, Icon: icon}
	for i := 0; i < n; i++ {
		label, icon := describe(d.Code[i], true)
		day := Day{Date: d.Time[i], High: d.Max[i], Low: d.Min[i], Label: label, Icon: icon}
		if i < len(d.Precip) && d.Precip[i] != nil {
			p := int(*d.Precip[i] + 0.5)
			day.Precip = &p
		}
		r.Days = append(r.Days, day)
	}
	return r, nil
}

// describe maps a WMO weather code to a label and one of the display's icon
// names: clear, clear-night, partly, cloudy, fog, rain, snow, storm.
func describe(code int, day bool) (label, icon string) {
	switch {
	case code == 0, code == 1:
		label, icon = "Clear", "clear"
		if code == 1 {
			label = "Mostly clear"
		}
		if !day {
			icon = "clear-night"
		}
	case code == 2:
		return "Partly cloudy", "partly"
	case code == 3:
		return "Overcast", "cloudy"
	case code == 45, code == 48:
		return "Fog", "fog"
	case code >= 51 && code <= 57:
		return "Drizzle", "rain"
	case code >= 61 && code <= 67:
		return "Rain", "rain"
	case code >= 71 && code <= 77:
		return "Snow", "snow"
	case code >= 80 && code <= 82:
		return "Showers", "rain"
	case code == 85, code == 86:
		return "Snow showers", "snow"
	case code >= 95:
		return "Thunderstorm", "storm"
	default:
		return "Unknown", "cloudy"
	}
	return label, icon
}
