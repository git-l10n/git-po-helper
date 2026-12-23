package util

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

func httpClient() *http.Client {
	var (
		timeout = time.Duration(10)
	)

	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   timeout * time.Second,
			KeepAlive: timeout * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   timeout * time.Second,
		ResponseHeaderTimeout: timeout * time.Second,
		ExpectContinueTimeout: timeout * time.Second,
		MaxIdleConns:          10,
		IdleConnTimeout:       timeout * time.Second,
		DisableCompression:    true,
		Proxy:                 http.ProxyFromEnvironment,
	}

	return &http.Client{Transport: tr}
}

func checkGitDownload(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("too many POT redirects")
	}
	if req.URL.Scheme != "https" || req.URL.User != nil || (req.URL.Host != "github.com" && req.URL.Host != "raw.githubusercontent.com") {
		return fmt.Errorf("untrusted Git POT URL %s", diagnosticLine(req.URL.String()))
	}
	return nil
}

func (c *ProjectPotConfig) httpDownload(fileName string, showProgress bool) error {
	URL := c.DownloadURL
	var (
		done = make(chan int, 1)
		wg   sync.WaitGroup
	)

	displayURL := diagnosticLine(URL)
	log.Debugf("will download %s to %s", displayURL, fileName)

	client := httpClient()
	if c.transport != nil {
		client.Transport = c.transport
	}
	req, err := http.NewRequest("GET", URL, nil)
	if err != nil {
		return err
	}

	if c.trustedDownload {
		if err := checkGitDownload(req, nil); err != nil {
			return err
		}
		client.CheckRedirect = checkGitDownload
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	c.resolvedURL = resp.Request.URL.String()
	if resp.StatusCode >= 300 || (c.trustedDownload && resp.StatusCode != http.StatusOK) {
		return fmt.Errorf("cannot access %s (status: %d)", displayURL, resp.StatusCode)
	}

	f, err := os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	if showProgress {
		contentLength, err := strconv.Atoi(resp.Header.Get("Content-Length"))
		if err != nil {
			log.Debugf("fail to get content-length: %s", err)
			contentLength = 0
		} else {
			log.Debugf("content-length for %s: %d", displayURL, contentLength)
		}

		wg.Add(1)
		go func(fullpath string, total int) {
			var (
				maxWidth = 60
				percent  float64
				stop     bool
				name     = filepath.Base(displayURL)
			)

			defer wg.Done()

			if total == 0 {
				return
			}

			for {
				select {
				case <-done:
					stop = true
				default:
				}

				if !stop {
					fi, err := os.Stat(fullpath)
					if err != nil {
						break
					}
					size := fi.Size()
					if size == 0 {
						size = 1
					}
					percent = float64(size) / float64(total) * 100
				} else {
					percent = 100
				}

				fmt.Fprintf(os.Stderr, "Download %s: %s %3.0f%%\r",
					name,
					strings.Repeat("#", int(percent/100*float64(maxWidth))),
					percent)

				if stop {
					break
				}

				time.Sleep(time.Second)
			}
			fmt.Fprintln(os.Stderr)
		}(fileName, contentLength)
	}

	_, err = io.Copy(f, resp.Body)
	if showProgress {
		done <- 1
		wg.Wait()
	}
	return err
}
