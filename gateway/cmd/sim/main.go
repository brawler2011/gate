package main

import (
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// sim emulates an Nginx-mirrored xelez/gate browser submission POST (application/x-www-form-urlencoded).
func main() {
	gatewayURL := flag.String("url", "http://localhost:8095/mirror/tester/?page=submit&action=submit", "gateway mirror endpoint URL")
	secret := flag.String("secret", "change-me-shared-secret", "X-Mirror-Secret header value")
	cookie := flag.String("cookie", "PHPSESSID=demo-session-101", "student Cookie header mirrored from browser")
	problemID := flag.String("problem", "10", "old xelez/gate problem_id")
	compiler := flag.String("compiler", "G++", "old xelez/gate _compiler form value")
	count := flag.Int("count", 1, "number of submissions to send")
	flag.Parse()

	client := &http.Client{Timeout: 5 * time.Second}
	for i := 0; i < *count; i++ {
		reqID := fmt.Sprintf("sim-%d-%d", time.Now().UnixNano(), i)
		form := url.Values{
			"problem_id": {*problemID},
			"_compiler":  {*compiler},
			"src":        {fmt.Sprintf("#include <iostream>\nint main() { std::cout << %d << \"\\n\"; }\n", i+1)},
		}
		req, err := http.NewRequest(http.MethodPost, *gatewayURL, strings.NewReader(form.Encode()))
		if err != nil {
			fmt.Fprintf(os.Stderr, "build request: %v\n", err)
			os.Exit(1)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", *cookie)
		req.Header.Set("X-Request-ID", reqID)
		if *secret != "" {
			req.Header.Set("X-Mirror-Secret", *secret)
		}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Fprintf(os.Stderr, "send #%d failed: %v\n", i+1, err)
			os.Exit(1)
		}
		_ = resp.Body.Close()
		fmt.Printf("mirrored request_id=%s -> HTTP %d\n", reqID, resp.StatusCode)
	}
}
