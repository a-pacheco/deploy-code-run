package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"unicode"
)

// ViaCEP API
type ViaCEP struct {
	Cep         string `json:"cep,omitempty"`
	Logradouro  string `json:"logradouro,omitempty"`
	Complemento string `json:"complemento,omitempty"`
	Bairro      string `json:"bairro,omitempty"`
	Localidade  string `json:"localidade,omitempty"`
	Uf          string `json:"uf,omitempty"`
	Unidade     string `json:"unidade,omitempty"`
	Ibge        string `json:"ibge,omitempty"`
	Gia         string `json:"gia,omitempty"`
	Erro        string `json:"erro,omitempty"` // omite se for false
}

type ErrorResponse struct {
	Message string `json:"message"`
}

// WeatherAPI API
type WeatherAPIResponse struct {
	Location Location `json:"location"`
	Current  Current  `json:"current"`
}

type Location struct {
	Name           string  `json:"name"`
	Region         string  `json:"region"`
	Country        string  `json:"country"`
	Lat            float64 `json:"lat"`
	Lon            float64 `json:"lon"`
	TzID           string  `json:"tz_id"`
	LocaltimeEpoch int64   `json:"localtime_epoch"`
	Localtime      string  `json:"localtime"`
}

type Current struct {
	LastUpdatedEpoch int64     `json:"last_updated_epoch"`
	LastUpdated      string    `json:"last_updated"`
	TempC            float64   `json:"temp_c"`
	TempF            float64   `json:"temp_f"`
	IsDay            int       `json:"is_day"`
	Condition        Condition `json:"condition"`
	WindMph          float64   `json:"wind_mph"`
	WindKph          float64   `json:"wind_kph"`
	WindDegree       int       `json:"wind_degree"`
	WindDir          string    `json:"wind_dir"`
	PressureMb       float64   `json:"pressure_mb"`
	PressureIn       float64   `json:"pressure_in"`
	PrecipMm         float64   `json:"precip_mm"`
	PrecipIn         float64   `json:"precip_in"`
	Humidity         int       `json:"humidity"`
	Cloud            int       `json:"cloud"`
	FeelslikeC       float64   `json:"feelslike_c"`
	FeelslikeF       float64   `json:"feelslike_f"`
	WindchillC       float64   `json:"windchill_c"`
	WindchillF       float64   `json:"windchill_f"`
	HeatindexC       float64   `json:"heatindex_c"`
	HeatindexF       float64   `json:"heatindex_f"`
	DewpointC        float64   `json:"dewpoint_c"`
	DewpointF        float64   `json:"dewpoint_f"`
	VisKm            float64   `json:"vis_km"`
	VisMiles         float64   `json:"vis_miles"`
	UV               float64   `json:"uv"`
	GustMph          float64   `json:"gust_mph"`
	GustKph          float64   `json:"gust_kph"`
	ShortRad         float64   `json:"short_rad"`
	DiffRad          float64   `json:"diff_rad"`
	DNI              float64   `json:"dni"`
	GTI              float64   `json:"gti"`
}

type Condition struct {
	Text string `json:"text"`
	Icon string `json:"icon"`
	Code int    `json:"code"`
}

// WeatherResponse
type WeatherResponse struct {
	TempC float64 `json:"temp_C"`
	TempF float64 `json:"temp_F"`
	TempK float64 `json:"temp_K"`
}

// Services
type WeatherService struct {
	SearchZipcode func(string, string) (*ViaCEP, error)
	SearchWeather func(string, string, string) (*WeatherAPIResponse, error)
}

func main() {

	service := &WeatherService{
		SearchZipcode: SearchZipcode,
		SearchWeather: SearchWeather,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", service.SearchWeatherHandler)

	http.ListenAndServe(":8080", mux)

}

func (s *WeatherService) SearchWeatherHandler(response http.ResponseWriter, request *http.Request) {

	if request.URL.Path != "/" {
		response.WriteHeader(http.StatusNotFound)
		return
	}

	zipcode := request.URL.Query().Get("cep")
	if !ValidateZipcodeFormat(zipcode) {
		response.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(response).Encode(ErrorResponse{Message: "invalid zipcode"})
		return
	}

	viaCepUrl := "http://viacep.com.br/ws/"
	viaCep, error := s.SearchZipcode(viaCepUrl, zipcode)
	if error != nil {
		log.Println("Error - Search Zipcode:", error)
		response.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(response).Encode(ErrorResponse{Message: "internal error"})
		return
	}

	if viaCep.Erro == "true" {
		response.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(response).Encode(ErrorResponse{Message: "can not find zipcode"})
		return
	}

	apiKey := os.Getenv("WEATHER_API_KEY")
	if apiKey == "" {
		panic("API Key not found.")
	}

	weatherAPIUrl := "https://api.weatherapi.com/v1/current.json"
	location := url.QueryEscape(viaCep.Localidade)
	weatherAPIResponse, error := s.SearchWeather(weatherAPIUrl, apiKey, location)
	if error != nil {
		log.Println("Error - Search Weather:", error)
		response.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(response).Encode(ErrorResponse{Message: "internal error"})

		return
	}

	weatherResponse := ConvertToWeatherResponse(weatherAPIResponse)

	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(http.StatusOK)

	json.NewEncoder(response).Encode(weatherResponse)
}

func SearchZipcode(url string, cep string) (*ViaCEP, error) {

	response, error := http.Get(url + cep + "/json/")
	if error != nil {
		return nil, error
	}

	defer response.Body.Close()

	body, error := io.ReadAll(response.Body)
	if error != nil {
		return nil, error
	}

	var viaCep ViaCEP
	error = json.Unmarshal(body, &viaCep)
	if error != nil {
		return nil, error
	}

	return &viaCep, nil
}

func ValidateZipcodeFormat(zipcode string) bool {
	if zipcode == "" {
		return false
	}

	if len(zipcode) != 8 {
		return false
	}
	for _, r := range zipcode {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func SearchWeather(url string, apiKey string, location string) (*WeatherAPIResponse, error) {

	response, error := http.Get(url + "?key=" + apiKey + "&q=" + location + "&aqi=no")
	if error != nil {
		return nil, error
	}

	defer response.Body.Close()

	body, error := io.ReadAll(response.Body)
	if error != nil {
		return nil, error
	}

	var weatherAPIResponse WeatherAPIResponse
	error = json.Unmarshal(body, &weatherAPIResponse)
	if error != nil {
		return nil, error
	}

	return &weatherAPIResponse, nil
}

func ConvertToWeatherResponse(apiResp *WeatherAPIResponse) WeatherResponse {
	return WeatherResponse{
		TempC: apiResp.Current.TempC,
		TempF: apiResp.Current.TempC*1.8 + 32,
		TempK: apiResp.Current.TempC + 273.0,
	}
}
