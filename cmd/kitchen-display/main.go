package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"kitchen-display/internal/media"
	"kitchen-display/internal/server"
	"kitchen-display/internal/state"
	"kitchen-display/internal/weather"
)

func main() {
	addr := env("ADDR", ":8090")
	dataDir := env("DATA_DIR", "data")
	webDir := env("WEB_DIR", "web/dist")

	store, err := state.Open(filepath.Join(dataDir, "state.json"))
	if err != nil {
		log.Fatalf("open state: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if wc := weatherClient(); wc != nil {
		go pollWeather(ctx, wc, store)
	} else {
		log.Print("weather disabled: set WEATHER_LAT and WEATHER_LON to enable")
	}

	srv := &http.Server{
		Addr: addr,
		Handler: server.New(store, server.Config{
			WebDir:         webDir,
			Media:          media.New(filepath.Join(dataDir, "media")),
			ImmichFrameURL: env("IMMICHFRAME_URL", "http://192.168.1.112:8080"),
			Build:          strconv.FormatInt(time.Now().Unix(), 36),
		}),
		ReadHeaderTimeout: 10 * time.Second,
		// No write timeout: /api/events is a long-lived stream.
	}
	go func() {
		<-ctx.Done()
		// Open event streams never go idle, so don't wait long for them.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			srv.Close()
		}
	}()

	log.Printf("listening on %s (web: %s, data: %s)", addr, webDir, dataDir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func weatherClient() *weather.Client {
	latS, lonS := env("WEATHER_LAT", ""), env("WEATHER_LON", "")
	if latS == "" || lonS == "" {
		return nil
	}
	lat, err1 := strconv.ParseFloat(latS, 64)
	lon, err2 := strconv.ParseFloat(lonS, 64)
	if err1 != nil || err2 != nil {
		log.Fatalf("WEATHER_LAT/WEATHER_LON must be decimal degrees, got %q, %q", latS, lonS)
	}
	units := strings.ToLower(env("WEATHER_UNITS", "metric"))
	if units != "metric" && units != "imperial" {
		log.Fatalf("WEATHER_UNITS must be metric or imperial, got %q", units)
	}
	return &weather.Client{Lat: lat, Lon: lon, Imperial: units == "imperial"}
}

// pollWeather refreshes the forecast every 15 minutes, retrying sooner after
// a failure. The last good report stays on screen in the meantime.
func pollWeather(ctx context.Context, wc *weather.Client, store *state.Store) {
	const interval, retry = 15 * time.Minute, 2 * time.Minute
	for {
		wait := interval
		report, err := wc.Fetch(ctx)
		if err != nil {
			log.Printf("weather: %v", err)
			wait = retry
		} else {
			store.SetWeather(report)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
