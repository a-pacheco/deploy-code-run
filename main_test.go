package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ------------------------------------------------------------
// Unit Test: ValidateZipcodeFormat
// ------------------------------------------------------------
func TestValidateZipcodeFormat(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"12345678", true},
		{"", false},
		{"123", false},
		{"abcdefgh", false},
		{"1234567a", false},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, ValidateZipcodeFormat(tt.input))
	}
}

// ------------------------------------------------------------
// Unit Test: ConvertToWeatherResponse
// ------------------------------------------------------------
func TestConvertToWeatherResponse(t *testing.T) {
	apiResp := &WeatherAPIResponse{
		Current: Current{TempC: 25},
	}

	resp := ConvertToWeatherResponse(apiResp)

	assert.Equal(t, 25.0, resp.TempC)
	assert.Equal(t, 77.0, resp.TempF)
	assert.Equal(t, 298.0, resp.TempK)
}

// ------------------------------------------------------------
// Integration Test: SearchZipcode using httptest.Server
// ------------------------------------------------------------
func TestSearchZipcode(t *testing.T) {

	// Fake ViaCEP server
	fakeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"localidade":"Rio","erro":""}`))
	}))
	defer fakeServer.Close()

	cep, err := SearchZipcode(fakeServer.URL+"/", "12345678")

	require.NoError(t, err)
	assert.Equal(t, "Rio", cep.Localidade)
}

// ------------------------------------------------------------
// Integration Test: SearchWeather using httptest.Server
// ------------------------------------------------------------
func TestSearchWeather(t *testing.T) {

	// Fake WeatherAPI server
	fakeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"current":{"temp_c":30}}`))
	}))
	defer fakeServer.Close()

	resp, err := SearchWeather(fakeServer.URL, "fake-key", "Rio")

	require.NoError(t, err)
	assert.Equal(t, 30.0, resp.Current.TempC)
}

// ------------------------------------------------------------
// Handler Test: Invalid zipcode
// ------------------------------------------------------------
func TestSearchWeatherHandler_InvalidZipcode(t *testing.T) {
	service := &WeatherService{}

	req := httptest.NewRequest(http.MethodGet, "/?cep=123", nil)
	rec := httptest.NewRecorder()

	service.SearchWeatherHandler(rec, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)

	var resp ErrorResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	assert.Equal(t, "invalid zipcode", resp.Message)
}

// ------------------------------------------------------------
// Handler Test: Zipcode not found (ViaCEP returns Erro="true")
// ------------------------------------------------------------
func TestSearchWeatherHandler_ZipcodeNotFound(t *testing.T) {
	service := &WeatherService{
		SearchZipcode: func(url, cep string) (*ViaCEP, error) {
			return &ViaCEP{Erro: "true"}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/?cep=12345678", nil)
	rec := httptest.NewRecorder()

	service.SearchWeatherHandler(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)

	var resp ErrorResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	assert.Equal(t, "can not find zipcode", resp.Message)
}

// ------------------------------------------------------------
// Handler Test: Internal error in SearchZipcode
// ------------------------------------------------------------
func TestSearchWeatherHandler_SearchZipcodeError(t *testing.T) {
	service := &WeatherService{
		SearchZipcode: func(url, cep string) (*ViaCEP, error) {
			return nil, errors.New("fake error")
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/?cep=12345678", nil)
	rec := httptest.NewRecorder()

	service.SearchWeatherHandler(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

// ------------------------------------------------------------
// Handler Test: Internal error in SearchWeather
// ------------------------------------------------------------
func TestSearchWeatherHandler_SearchWeatherError(t *testing.T) {
	service := &WeatherService{
		SearchZipcode: func(url, cep string) (*ViaCEP, error) {
			return &ViaCEP{Localidade: "Rio"}, nil
		},
		SearchWeather: func(url, apiKey, loc string) (*WeatherAPIResponse, error) {
			return nil, errors.New("fake error")
		},
	}

	os.Setenv("WEATHER_API_KEY", "fake-key")

	req := httptest.NewRequest(http.MethodGet, "/?cep=12345678", nil)
	rec := httptest.NewRecorder()

	service.SearchWeatherHandler(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

// ------------------------------------------------------------
// Handler Test: Successful request
// ------------------------------------------------------------
func TestSearchWeatherHandler_Success(t *testing.T) {
	service := &WeatherService{
		SearchZipcode: func(url, cep string) (*ViaCEP, error) {
			return &ViaCEP{Localidade: "Rio"}, nil
		},
		SearchWeather: func(url, apiKey, loc string) (*WeatherAPIResponse, error) {
			return &WeatherAPIResponse{
				Current: Current{TempC: 20.0},
			}, nil
		},
	}

	os.Setenv("WEATHER_API_KEY", "fake-key")

	req := httptest.NewRequest(http.MethodGet, "/?cep=12345678", nil)
	rec := httptest.NewRecorder()

	service.SearchWeatherHandler(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var resp WeatherResponse
	err := json.Unmarshal(rec.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, 20.0, resp.TempC)
	assert.Equal(t, 68.0, resp.TempF)
	assert.Equal(t, 293.0, resp.TempK)
}

// ------------------------------------------------------------
// Handler Test: API key not found (panic expected)
// ------------------------------------------------------------
func TestSearchWeatherHandler_ApiKeyNotFound(t *testing.T) {
	// Ensure the environment variable is NOT set
	os.Unsetenv("WEATHER_API_KEY")

	// Mock only SearchZipcode so the handler reaches the API key check
	service := &WeatherService{
		SearchZipcode: func(url, cep string) (*ViaCEP, error) {
			return &ViaCEP{Localidade: "Rio"}, nil
		},
		SearchWeather: func(url, apiKey, loc string) (*WeatherAPIResponse, error) {
			return nil, nil // will never be called
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/?cep=12345678", nil)
	rec := httptest.NewRecorder()

	// Expect panic
	assert.PanicsWithValue(t, "API key not found", func() {
		service.SearchWeatherHandler(rec, req)
	})
}

// ------------------------------------------------------------
// Handler Test: Invalid path should return 404
// ------------------------------------------------------------
func TestSearchWeatherHandler_InvalidPath(t *testing.T) {
	// Service with minimal mocks (never reached in this test)
	service := &WeatherService{
		SearchZipcode: func(url, cep string) (*ViaCEP, error) {
			return nil, nil
		},
		SearchWeather: func(url, apiKey, loc string) (*WeatherAPIResponse, error) {
			return nil, nil
		},
	}

	// Request to an invalid path
	req := httptest.NewRequest(http.MethodGet, "/invalid", nil)
	rec := httptest.NewRecorder()

	// Execute handler
	service.SearchWeatherHandler(rec, req)

	// Assert 404 Not Found
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
