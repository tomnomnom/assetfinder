package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

func main() {
	var subsOnly bool

	var (
		useCertSpotter    bool
		useHackerTarget   bool
		useThreatCrowd    bool
		useCrtSh          bool
		useFacebook       bool
		useVirusTotal     bool
		useFindSubDomains bool
		useUrlscan        bool
		useBufferOverrun  bool
	)

	flag.BoolVar(&subsOnly, "subs-only", false, "Only include subdomains of search domain")
	flag.BoolVar(&useCertSpotter, "use-certspotter", true, "Enable CertSpotter source")
	flag.BoolVar(&useHackerTarget, "use-hackertarget", true, "Enable HackerTarget source")
	flag.BoolVar(&useThreatCrowd, "use-threatcrowd", true, "Enable ThreatCrowd source")
	flag.BoolVar(&useCrtSh, "use-crtsh", true, "Enable CrtSh source")
	flag.BoolVar(&useFacebook, "use-facebook", true, "Enable Facebook source")
	flag.BoolVar(&useVirusTotal, "use-virustotal", true, "Enable VirusTotal source")
	flag.BoolVar(&useFindSubDomains, "use-findsubdomains", true, "Enable FindSubDomains source")
	flag.BoolVar(&useUrlscan, "use-urlscan", true, "Enable Urlscan source")
	flag.BoolVar(&useBufferOverrun, "use-bufferoverrun", true, "Enable BufferOverrun source")
	flag.Parse()

	useSources := map[string]bool{
		"certspotter":    useCertSpotter,
		"hackertarget":   useHackerTarget,
		"threatcrowd":    useThreatCrowd,
		"crtsh":          useCrtSh,
		"facebook":       useFacebook,
		"virustotal":     useVirusTotal,
		"findsubdomains": useFindSubDomains,
		"urlscan":        useUrlscan,
		"bufferoverrun":  useBufferOverrun,
	}

	var domains io.Reader
	domains = os.Stdin

	domain := flag.Arg(0)
	if domain != "" {
		domains = strings.NewReader(domain)
	}

	var sources []fetchFn
	for source, enabled := range useSources {
		if enabled {
			switch source {
			case "certspotter":
				sources = append(sources, fetchCertSpotter)
			case "hackertarget":
				sources = append(sources, fetchHackerTarget)
			case "threatcrowd":
				sources = append(sources, fetchThreatCrowd)
			case "crtsh":
				sources = append(sources, fetchCrtSh)
			case "facebook":
				sources = append(sources, fetchFacebook)
			case "virustotal":
				sources = append(sources, fetchVirusTotal)
			case "findsubdomains":
				sources = append(sources, fetchFindSubDomains)
			case "urlscan":
				sources = append(sources, fetchUrlscan)
			case "bufferoverrun":
				sources = append(sources, fetchBufferOverrun)
			}
		}
	}

	out := make(chan string)
	var wg sync.WaitGroup

	sc := bufio.NewScanner(domains)
	rl := newRateLimiter(time.Second)

	for sc.Scan() {
		domain := strings.ToLower(sc.Text())

		// call each of the source workers in a goroutine
		for _, source := range sources {
			wg.Add(1)
			fn := source

			go func() {
				defer wg.Done()

				rl.Block(fmt.Sprintf("%#v", fn))
				names, err := fn(domain)

				if err != nil {
					//fmt.Fprintf(os.Stderr, "err: %s\n", err)
					return
				}

				for _, n := range names {
					n = cleanDomain(n)
					if subsOnly && !strings.HasSuffix(n, domain) {
						continue
					}
					out <- n
				}
			}()
		}
	}

	// close the output channel when all the workers are done
	go func() {
		wg.Wait()
		close(out)
	}()

	// track what we've already printed to avoid duplicates
	printed := make(map[string]bool)

	for n := range out {
		if _, ok := printed[n]; ok {
			continue
		}
		printed[n] = true

		fmt.Println(n)
	}
}

type fetchFn func(string) ([]string, error)

func httpGet(url string) ([]byte, error) {
	res, err := http.Get(url)
	if err != nil {
		return []byte{}, err
	}

	raw, err := ioutil.ReadAll(res.Body)

	res.Body.Close()
	if err != nil {
		return []byte{}, err
	}

	return raw, nil
}

func cleanDomain(d string) string {
	d = strings.ToLower(d)

	// no idea what this is, but we can't clean it ¯\_(ツ)_/¯
	if len(d) < 2 {
		return d
	}

	if d[0] == '*' || d[0] == '%' {
		d = d[1:]
	}

	if d[0] == '.' {
		d = d[1:]
	}

	return d

}

func fetchJSON(url string, wrapper interface{}) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)

	return dec.Decode(wrapper)
}
