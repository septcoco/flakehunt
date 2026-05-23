package main

import (
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

type xmlTestSuites struct {
	XMLName xml.Name       `xml:"testsuites"`
	Suites  []xmlTestSuite `xml:"testsuite"`
}

type xmlTestSuite struct {
	Suites []xmlTestSuite `xml:"testsuite"`
	Cases  []xmlTestCase  `xml:"testcase"`
}

type xmlTestCase struct {
	Name      string   `xml:"name,attr"`
	ClassName string   `xml:"classname,attr"`
	Failure   *xmlLeaf `xml:"failure"`
	Error     *xmlLeaf `xml:"error"`
	Skipped   *xmlLeaf `xml:"skipped"`
}

type xmlLeaf struct{}

func (x *xmlLeaf) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return d.Skip()
}

type outcome int8

const (
	outcomePass outcome = iota
	outcomeFail
	outcomeSkip
)

type result struct {
	id    string
	class string
	out   outcome
}

func parseFile(data []byte) []result {
	var roots xmlTestSuites
	if xml.Unmarshal(data, &roots) == nil && len(roots.Suites) > 0 {
		return fromSuites(roots.Suites)
	}
	var root xmlTestSuite
	if xml.Unmarshal(data, &root) == nil {
		return fromSuite(root)
	}
	return nil
}

func fromSuites(ss []xmlTestSuite) []result {
	var out []result
	for _, s := range ss {
		out = append(out, fromSuite(s)...)
	}
	return out
}

func fromSuite(s xmlTestSuite) []result {
	var out []result
	for _, tc := range s.Cases {
		o := outcomePass
		switch {
		case tc.Error != nil:
			o = outcomeFail
		case tc.Failure != nil:
			o = outcomeFail
		case tc.Skipped != nil:
			o = outcomeSkip
		}
		out = append(out, result{
			id:    tc.ClassName + "::" + tc.Name,
			class: tc.ClassName,
			out:   o,
		})
	}
	for _, sub := range s.Suites {
		out = append(out, fromSuite(sub)...)
	}
	return out
}

type testStats struct {
	id    string
	class string
	pass  int
	fail  int
}

type testEntry struct {
	ID       string  `json:"id"`
	Class    string  `json:"class"`
	Pass     int     `json:"pass"`
	Ran      int     `json:"ran"`
	Passrate float64 `json:"passrate"`
	Score    float64 `json:"score"`
	status   string
}

func main() {
	n := flag.Int("n", 10, "number of runs")
	junit := flag.String("junit", "", "path or glob to JUnit XML")
	asJSON := flag.Bool("json", false, "emit JSON output")
	flag.Parse()
	cmd := flag.Args()

	if *junit == "" || len(cmd) == 0 {
		fmt.Fprintln(os.Stderr, "usage: flakehunt -n N -junit <path> -- <test command...>")
		os.Exit(2)
	}

	totals := map[string]*testStats{}
	goodRuns := 0

	for i := 0; i < *n; i++ {
		c := exec.Command(cmd[0], cmd[1:]...)
		_ = c.Run()

		matches, _ := filepath.Glob(*junit)
		var run []result
		for _, f := range matches {
			data, err := os.ReadFile(f)
			if err == nil {
				run = append(run, parseFile(data)...)
			}
		}
		if len(run) == 0 {
			continue
		}
		goodRuns++
		for _, r := range run {
			if r.out == outcomeSkip {
				continue
			}
			s := totals[r.id]
			if s == nil {
				s = &testStats{id: r.id, class: r.class}
				totals[r.id] = s
			}
			if r.out == outcomePass {
				s.pass++
			} else {
				s.fail++
			}
		}
	}

	if goodRuns == 0 {
		fmt.Fprintf(os.Stderr, "no JUnit XML found at %q; configure your test command to write JUnit XML to that path\n", *junit)
		os.Exit(2)
	}

	var flaky, alwaysFail, alwaysPass []testEntry
	for _, s := range totals {
		ran := s.pass + s.fail
		if ran == 0 {
			continue
		}
		pr := float64(s.pass) / float64(ran)
		sc := 1 - 2*math.Abs(pr-0.5)
		e := testEntry{
			ID:       s.id,
			Class:    s.class,
			Pass:     s.pass,
			Ran:      ran,
			Passrate: pr,
			Score:    sc,
		}
		switch {
		case s.pass > 0 && s.fail > 0:
			e.status = "flaky"
			flaky = append(flaky, e)
		case s.fail == ran:
			e.status = "always-fail"
			alwaysFail = append(alwaysFail, e)
		default:
			e.status = "always-pass"
			alwaysPass = append(alwaysPass, e)
		}
	}

	rank := func(ts []testEntry) {
		sort.Slice(ts, func(i, j int) bool {
			a, b := ts[i], ts[j]
			if a.Score != b.Score {
				return a.Score > b.Score
			}
			if a.Ran != b.Ran {
				return a.Ran > b.Ran
			}
			return a.ID < b.ID
		})
	}
	rank(flaky)
	rank(alwaysFail)
	rank(alwaysPass)

	if *asJSON {
		all := append(append(flaky, alwaysFail...), alwaysPass...)
		type jsonOut struct {
			Runs  int         `json:"runs"`
			Tests []testEntry `json:"tests"`
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(jsonOut{Runs: *n, Tests: all})
		if len(flaky) > 0 {
			os.Exit(1)
		}
		return
	}

	if len(flaky) == 0 {
		fmt.Println("no flaky tests found")
	} else {
		for _, e := range flaky {
			fmt.Printf("FLAKY  %-60s  pass=%d/%d\n", e.ID, e.Pass, e.Ran)
		}
	}

	fmt.Printf("\nalways-pass: %d  always-fail: %d  flaky: %d\n", len(alwaysPass), len(alwaysFail), len(flaky))

	if len(alwaysFail) > 0 {
		fmt.Println("\nalways-fail:")
		for _, e := range alwaysFail {
			fmt.Printf("  %s\n", e.ID)
		}
	}

	if len(flaky) > 0 {
		os.Exit(1)
	}
}
