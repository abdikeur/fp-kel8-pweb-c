package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type WeatherInfo struct {
	Summary     string
	DeliveryEst string
}

type openMeteoResponse struct {
	Current struct {
		Temperature float64 `json:"temperature_2m"`
		WeatherCode int     `json:"weather_code"`
	} `json:"current"`
}

var (
	weatherCache   WeatherInfo
	weatherExpires time.Time
	weatherMu      sync.Mutex
)

func getSurabayaWeather() WeatherInfo {
	weatherMu.Lock()
	defer weatherMu.Unlock()

	if time.Now().Before(weatherExpires) && weatherCache.Summary != "" {
		return weatherCache
	}

	fallback := WeatherInfo{
		Summary:     "Surabaya",
		DeliveryEst: "Normal delivery time",
	}

	client := &http.Client{Timeout: 3 * time.Second}
	url := "https://api.open-meteo.com/v1/forecast?latitude=-7.2575&longitude=112.7521&current=temperature_2m,weather_code"

	resp, err := client.Get(url)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return fallback
	}
	defer resp.Body.Close()

	var data openMeteoResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return fallback
	}

	condition, est := describeWeather(data.Current.WeatherCode)
	weatherCache = WeatherInfo{
		Summary:     fmt.Sprintf("Surabaya %.1f°C (%s)", data.Current.Temperature, condition),
		DeliveryEst: est,
	}
	weatherExpires = time.Now().Add(10 * time.Minute)
	return weatherCache
}

func describeWeather(code int) (string, string) {
	switch {
	case code == 0:
		return "Clear", "Normal delivery time"
	case code >= 1 && code <= 3:
		return "Partly cloudy", "Normal delivery time"
	case (code >= 51 && code <= 67) || (code >= 80 && code <= 82):
		return "Rainy", "Rainy weather: expect +10 mins delivery time"
	case code >= 95:
		return "Thunderstorm", "Heavy storm: delivery may be delayed"
	default:
		return "Cloudy", "Normal delivery time"
	}
}
