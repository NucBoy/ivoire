package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDeliveryConfirmation(t *testing.T) {
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{`{"success":true,"result":{"queued":["user@example.org"]}}`, true},
		{`{"success":true,"result":{"delivered":["user@example.org"]}}`, true},
		{`{"success":true,"result":{"suppressed_recipients":["user@example.org"]}}`, false},
		{`{"success":true,"result":{"queued":["other@example.org"]}}`, false},
		{`{"success":false}`, false},
	} {
		res := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}
		if (checkDelivery(res, "user@example.org") == nil) != tc.ok {
			t.Errorf("unexpected delivery status for %s", tc.body)
		}
	}
}
