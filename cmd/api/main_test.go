package main

import (
	"fmt"
	"io"
	"net/http/httptest"
	"testing"

	fiber "github.com/gofiber/fiber/v3"
)

// get runs one request through a throwaway app whose only route is handler
// and returns the response body
func get(t *testing.T, route, url string, handler fiber.Handler) string {
	t.Helper()
	app := fiber.New()
	app.Get(route, handler)

	resp, err := app.Test(httptest.NewRequest("GET", url, nil))
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(body)
}

func TestParseSteamID(t *testing.T) {
	handler := func(c fiber.Ctx) error {
		id, ok := parseSteamID(c)
		if !ok {
			return c.SendString("invalid")
		}
		return c.SendString(fmt.Sprint(id))
	}

	cases := map[string]string{
		"76561198874492341":    "76561198874492341",
		"9223372036854775807":  "9223372036854775807", // MaxInt64, still fits bigint
		"9223372036854775808":  "invalid",             // MaxInt64 + 1
		"99999999999999999999": "invalid",             // overflows uint64
		"0":                    "invalid",             // bots / nobody
		"abc":                  "invalid",
		"-5":                   "invalid",
		"12abc":                "invalid",
	}
	for in, want := range cases {
		if got := get(t, "/p/:steamid", "/p/"+in, handler); got != want {
			t.Errorf("parseSteamID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPageParams(t *testing.T) {
	handler := func(c fiber.Ctx) error {
		limit, offset := pageParams(c)
		return c.SendString(fmt.Sprintf("%d,%d", limit, offset))
	}

	cases := map[string]string{
		"":                      "20,0", // defaults
		"?limit=5&offset=10":    "5,10",
		"?limit=100000":         "100,0", // capped
		"?limit=0":              "1,0",
		"?limit=-3&offset=-7":   "1,0",
		"?limit=abc&offset=xyz": "20,0", // not numbers: defaults
	}
	for query, want := range cases {
		if got := get(t, "/list", "/list"+query, handler); got != want {
			t.Errorf("pageParams(%q) = %s, want %s", query, got, want)
		}
	}
}
