package main

import (
	"encoding/json"
	"math"
	"strconv"
)

type point struct {
	At    float64
	Value float64
}
type resultSeries struct {
	Job    string
	Points []point
}
type queryResult struct {
	Valid  bool
	Series []resultSeries
}

func parseResult(body []byte) queryResult {
	var raw struct {
		Status string `json:"status"`
		Data   struct {
			ResultType string `json:"resultType"`
			Result     []struct {
				Metric map[string]string `json:"metric"`
				Values [][]any           `json:"values"`
				Value  []any             `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &raw) != nil || raw.Status != "success" {
		return queryResult{}
	}
	out := queryResult{Valid: true}
	for _, s := range raw.Data.Result {
		points := s.Values
		if len(points) == 0 && len(s.Value) == 2 {
			points = [][]any{s.Value}
		}
		row := resultSeries{Job: s.Metric["job"]}
		for _, pair := range points {
			if len(pair) != 2 {
				continue
			}
			at := number(pair[0])
			value := number(pair[1])
			if !math.IsNaN(at) && !math.IsNaN(value) && !math.IsInf(value, 0) {
				row.Points = append(row.Points, point{at, value})
			}
		}
		if len(row.Points) > 0 {
			out.Series = append(out.Series, row)
		}
	}
	return out
}
func number(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		n, e := strconv.ParseFloat(x, 64)
		if e == nil {
			return n
		}
	}
	return math.NaN()
}
func (r queryResult) HasBaseline(onset int64) bool {
	before, after := false, false
	for _, s := range r.Series {
		for _, p := range s.Points {
			if p.At < float64(onset-5*60) {
				before = true
			}
			if p.At > float64(onset+5*60) {
				after = true
			}
		}
	}
	return before && after
}
func (r queryResult) ShowsRatioChange(affected string, onset int64) bool {
	type pair struct {
		beforeSum, afterSum float64
		beforeN, afterN     int
	}
	byJob := map[string]*pair{}
	for _, s := range r.Series {
		if s.Job == "" {
			continue
		}
		agg := byJob[s.Job]
		if agg == nil {
			agg = &pair{}
			byJob[s.Job] = agg
		}
		for _, p := range s.Points {
			if p.At < float64(onset-5*60) && p.At > float64(onset-45*60) {
				agg.beforeSum += p.Value
				agg.beforeN++
			}
			if p.At > float64(onset+5*60) {
				agg.afterSum += p.Value
				agg.afterN++
			}
		}
	}
	a, d := byJob[affected], byJob["gateway"]
	if a == nil || d == nil || a.beforeN == 0 || a.afterN == 0 || d.beforeN == 0 || d.afterN == 0 {
		return false
	}
	pre := a.beforeSum / float64(a.beforeN)
	post := a.afterSum / float64(a.afterN)
	decoyPre := d.beforeSum / float64(d.beforeN)
	decoyPost := d.afterSum / float64(d.afterN)
	return pre > 0 && decoyPre > 0 && post/pre > 3 && decoyPost/decoyPre < 1.5 && decoyPost/decoyPre > 0.7
}
