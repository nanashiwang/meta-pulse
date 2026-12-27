package analytics

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
)

type Ratio struct {
	Numerator   int `json:"numerator"`
	Denominator int `json:"denominator"`
}
type Daily struct {
	Date       string `json:"date"`
	Registered int    `json:"registered"`
	Visitors   int    `json:"visitors"`
	Active     int    `json:"active"`
	Effective  int    `json:"effective"`
	Authors    int    `json:"authors"`
	Answerers  int    `json:"answerers"`
	Posts      int    `json:"posts"`
	Answers    int    `json:"answers"`
	Observed   bool   `json:"observed"`
}
type Cohort struct {
	Date                string `json:"date"`
	Registered          int    `json:"registered"`
	D1                  *Ratio `json:"d1"`
	D7                  *Ratio `json:"d7"`
	D30                 *Ratio `json:"d30"`
	WorkdaysKnown       bool   `json:"workdays_known"`
	WorkdaysMature      bool   `json:"workdays_mature"`
	MissingCalendarYear int    `json:"missing_calendar_year,omitempty"`
	WorkdayEnd          string `json:"workday_end,omitempty"`
	WorkdayUsers        int    `json:"workday_users"`
	WorkdayActiveDays   int    `json:"workday_active_days"`
	WorkdayDistribution [8]int `json:"workday_distribution"`
}

// HelpHealth is absent until Answer has usable intent data. An empty mature
// cohort, unlike an unavailable projection, still has a known denominator of 0.
type HelpHealth struct {
	Unsolved         int    `json:"unsolved"`
	Reply24h         Ratio  `json:"reply24h"`
	FirstReplyMedian *int64 `json:"first_reply_median_seconds"`
}

type Summary struct {
	Registered       int         `json:"registered"`
	Available        int         `json:"available"`
	Activated        int         `json:"activated"`
	New7             int         `json:"new7"`
	DAU              *int        `json:"dau"`
	WAU              *int        `json:"wau"`
	MAU              *int        `json:"mau"`
	EffectiveDAU     *int        `json:"effective_dau"`
	EffectiveWAU     *int        `json:"effective_wau"`
	EffectiveMAU     *int        `json:"effective_mau"`
	Authors7         int         `json:"authors7"`
	FirstAuthors7    int         `json:"first_authors7"`
	RepeatAuthors7   int         `json:"repeat_authors7"`
	Top3PostShare7   Ratio       `json:"top3_post_share7"`
	Answerers7       int         `json:"answerers7"`
	Posts7           int         `json:"posts7"`
	Answers7         int         `json:"answers7"`
	Unanswered       int         `json:"unanswered"`
	Help             *HelpHealth `json:"help"`
	Reply24h         Ratio       `json:"reply24h"`
	FirstReplyMedian *int64      `json:"first_reply_median_seconds"`
}
type Conversion struct {
	WindowDays int    `json:"window_days"`
	Rate       Ratio  `json:"rate"`
	Matched    int    `json:"matched"`
	Registered int    `json:"registered"`
	Median     *int64 `json:"median_seconds"`
	P75        *int64 `json:"p75_seconds"`
}
type Report struct {
	AsOf          string     `json:"as_of"`
	StartedAt     int64      `json:"started_at"`
	FirstFullDay  string     `json:"first_full_day"`
	Summary       Summary    `json:"summary"`
	Daily         []Daily    `json:"daily"`
	Cohorts       []Cohort   `json:"cohorts"`
	Conversion    Conversion `json:"conversion"`
	CalendarYears []int      `json:"calendar_years"`
}
type registration struct {
	ID string
	At int64
}
type activity struct{ User, Day, Kind string }

const validQuestion = "q.status IN(1,2)"
const publicHelp = "q.metar_kind='help' AND q.`show`=1"

func eligible(alias string) string {
	return "NOT EXISTS(SELECT 1 FROM user_role_rel r WHERE r.user_id=" + alias + ".id AND r.role_id=2) AND NOT EXISTS(SELECT 1 FROM metar_ops_label l WHERE l.user_id=" + alias + ".id AND l.label='内部测试')"
}
func quantile(v []int64, p int) *int64 {
	if len(v) == 0 {
		return nil
	}
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	i := (len(v)*p+99)/100 - 1
	x := v[i]
	return &x
}
func (s *Store) Report(ctx context.Context, admin string, days int) (Report, error) {
	out := Report{Daily: []Daily{}, Cohorts: []Cohort{}, CalendarYears: calendarYears(), Conversion: Conversion{WindowDays: 7}}
	if e := s.CheckAdmin(ctx, admin); e != nil {
		return out, e
	}
	if days != 7 && days != 30 && days != 90 {
		return out, ErrInvalid
	}
	today := StartDay(s.Now())
	start := today.AddDate(0, 0, -days)
	lookback := start
	if days < 30 {
		lookback = today.AddDate(0, 0, -30)
	}
	out.AsOf = Day(today.AddDate(0, 0, -1))
	if e := s.DB.QueryRowContext(ctx, "SELECT started_at FROM metar_ops_config WHERE id=1").Scan(&out.StartedAt); e != nil {
		return out, e
	}
	first := StartDay(time.Unix(out.StartedAt, 0))
	if time.Unix(out.StartedAt, 0).After(first) {
		first = first.AddDate(0, 0, 1)
	}
	out.FirstFullDay = Day(first)
	q := "SELECT COUNT(*),COALESCE(SUM(u.status=1),0),COALESCE(SUM(u.status=1 AND u.mail_status=1),0) FROM `user` u WHERE " + eligible("u")
	if e := s.DB.QueryRowContext(ctx, q).Scan(&out.Summary.Registered, &out.Summary.Available, &out.Summary.Activated); e != nil {
		return out, e
	}
	rows, e := s.DB.QueryContext(ctx, "SELECT u.id,UNIX_TIMESTAMP(u.created_at) FROM `user` u WHERE u.created_at>=FROM_UNIXTIME(?) AND u.created_at<FROM_UNIXTIME(?) AND "+eligible("u")+" ORDER BY u.id LIMIT 50001", lookback.Unix(), today.Unix())
	if e != nil {
		return out, e
	}
	users := []registration{}
	for rows.Next() {
		var u registration
		if e = rows.Scan(&u.ID, &u.At); e != nil {
			rows.Close()
			return out, e
		}
		users = append(users, u)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(users) > 50000 {
		return out, ErrLimit
	}
	acts := []activity{}
	// Content facts are read from Answer; current moderation state determines validity.
	queries := []string{
		"SELECT d.user_id,d.day,IF(d.effective,'read','visit') FROM metar_ops_day d JOIN `user` u ON u.id=d.user_id WHERE d.day>=? AND d.day<? AND " + eligible("u"),
		"SELECT q.user_id,DATE_FORMAT(CONVERT_TZ(q.created_at,'+00:00','+08:00'),'%Y-%m-%d'),'question' FROM question q JOIN `user` u ON u.id=q.user_id WHERE " + validQuestion + " AND q.created_at>=FROM_UNIXTIME(?) AND q.created_at<FROM_UNIXTIME(?) AND " + eligible("u"),
		"SELECT a.user_id,DATE_FORMAT(CONVERT_TZ(a.created_at,'+00:00','+08:00'),'%Y-%m-%d'),'answer' FROM answer a JOIN question q ON q.id=a.question_id JOIN `user` u ON u.id=a.user_id WHERE a.status=1 AND " + validQuestion + " AND a.created_at>=FROM_UNIXTIME(?) AND a.created_at<FROM_UNIXTIME(?) AND " + eligible("u"),
	}
	for i, query := range queries {
		var args []any
		if i == 0 {
			args = []any{Day(lookback), Day(today)}
		} else {
			args = []any{lookback.Unix(), today.Unix()}
		}
		rows, e = s.DB.QueryContext(ctx, query+" LIMIT 200001", args...)
		if e != nil {
			return out, e
		}
		n := 0
		for rows.Next() {
			var a activity
			if e = rows.Scan(&a.User, &a.Day, &a.Kind); e != nil {
				rows.Close()
				return out, e
			}
			acts = append(acts, a)
			n++
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
		if n > 200000 {
			return out, ErrLimit
		}
	}
	out.Daily, out.Cohorts = aggregate(users, acts, start, today, first)
	active, effective := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, a := range acts {
		if active[a.Day] == nil {
			active[a.Day] = map[string]bool{}
		}
		active[a.Day][a.User] = true
		if a.Kind != "visit" {
			if effective[a.Day] == nil {
				effective[a.Day] = map[string]bool{}
			}
			effective[a.Day][a.User] = true
		}
	}
	distinct := func(m map[string]map[string]bool, n int) *int {
		if today.AddDate(0, 0, -n).Before(first) {
			return nil
		}
		set := map[string]bool{}
		for d := today.AddDate(0, 0, -n); d.Before(today); d = d.AddDate(0, 0, 1) {
			for id := range m[Day(d)] {
				set[id] = true
			}
		}
		v := len(set)
		return &v
	}
	out.Summary.DAU = distinct(active, 1)
	out.Summary.WAU = distinct(active, 7)
	out.Summary.MAU = distinct(active, 30)
	out.Summary.EffectiveDAU = distinct(effective, 1)
	out.Summary.EffectiveWAU = distinct(effective, 7)
	out.Summary.EffectiveMAU = distinct(effective, 30)
	weekStart := today.AddDate(0, 0, -7)
	week := Day(weekStart)
	authors := out.Summary.weeklySupply(acts, week, Day(today))
	out.Summary.FirstAuthors7, e = s.firstAuthors(ctx, authors, weekStart)
	if e != nil {
		return out, e
	}
	for _, u := range users {
		if Day(time.Unix(u.At, 0)) >= week {
			out.Summary.New7++
		}
	}
	rows, e = s.DB.QueryContext(ctx, "SELECT day,COUNT(*) FROM metar_ops_day WHERE user_id IS NULL AND day>=? AND day<? GROUP BY day", Day(start), Day(today))
	if e != nil {
		return out, e
	}
	visits := map[string]int{}
	for rows.Next() {
		var d string
		var n int
		if e = rows.Scan(&d, &n); e != nil {
			rows.Close()
			return out, e
		}
		visits[d] = n
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for i := range out.Daily {
		out.Daily[i].Visitors = visits[out.Daily[i].Date]
	}
	if e = s.contentHealth(ctx, &out, today); e != nil {
		return out, e
	}
	if e = s.conversion(ctx, &out, start, today); e != nil {
		return out, e
	}
	// Last and optional: an older Answer schema must not break site-wide metrics.
	out.Summary.Help = s.helpHealth(ctx, today)
	return out, nil
}

// weeklySupply uses the same moderated, eligible activity rows as daily trends.
// Return only the IDs needed for the historical first-post check, never a ranking.
func (s *Summary) weeklySupply(acts []activity, from, until string) []string {
	posts, answerers := map[string]int{}, map[string]bool{}
	for _, a := range acts {
		if a.Day < from || a.Day >= until {
			continue
		}
		switch a.Kind {
		case "question":
			posts[a.User]++
			s.Posts7++
		case "answer":
			answerers[a.User] = true
			s.Answers7++
		}
	}
	s.Authors7, s.Answerers7 = len(posts), len(answerers)
	for _, n := range posts {
		if n >= 2 {
			s.RepeatAuthors7++
		}
	}
	counts := slices.Sorted(maps.Values(posts))
	s.Top3PostShare7.Denominator = s.Posts7
	for _, n := range counts[max(0, len(counts)-3):] {
		s.Top3PostShare7.Numerator += n
	}
	return slices.Collect(maps.Keys(posts))
}

// The report lookback is not an author's lifetime. Restrict history to this
// week's eligible authors and batch by Answer's indexed question.user_id.
func (s *Store) firstAuthors(ctx context.Context, authors []string, week time.Time) (int, error) {
	first := 0
	for batch := range slices.Chunk(authors, 500) {
		args := make([]any, 0, len(batch)+1)
		for _, id := range batch {
			args = append(args, id)
		}
		args = append(args, week.Unix())
		q := "SELECT COUNT(*) FROM `user` u WHERE u.id IN (?" + strings.Repeat(",?", len(batch)-1) + ") AND " + eligible("u") +
			" AND NOT EXISTS(SELECT 1 FROM question q WHERE q.user_id=u.id AND " + validQuestion + " AND q.created_at<FROM_UNIXTIME(?))"
		var n int
		if err := s.DB.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			return 0, err
		}
		first += n
	}
	return first, nil
}

func aggregate(users []registration, acts []activity, start, today, first time.Time) ([]Daily, []Cohort) {
	active, effective, authors, answerers := map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]map[string]bool{}
	posts, answers, newusers := map[string]int{}, map[string]int{}, map[string][]registration{}
	add := func(m map[string]map[string]bool, d, id string) {
		if m[d] == nil {
			m[d] = map[string]bool{}
		}
		m[d][id] = true
	}
	for _, a := range acts {
		add(active, a.Day, a.User)
		if a.Kind != "visit" {
			add(effective, a.Day, a.User)
		}
		if a.Kind == "question" {
			posts[a.Day]++
			add(authors, a.Day, a.User)
		}
		if a.Kind == "answer" {
			answers[a.Day]++
			add(answerers, a.Day, a.User)
		}
	}
	for _, u := range users {
		d := Day(time.Unix(u.At, 0))
		newusers[d] = append(newusers[d], u)
	}
	daily, cohorts := []Daily{}, []Cohort{}
	for d := start; d.Before(today); d = d.AddDate(0, 0, 1) {
		key := Day(d)
		members := newusers[key]
		daily = append(daily, Daily{Date: key, Registered: len(members), Active: len(active[key]), Effective: len(effective[key]), Authors: len(authors[key]), Answerers: len(answerers[key]), Posts: posts[key], Answers: answers[key], Observed: !d.Before(first)})
		c := Cohort{Date: key, Registered: len(members)}
		retention := func(n int) *Ratio {
			target := d.AddDate(0, 0, n)
			if d.Before(first) || !target.Before(today) {
				return nil
			}
			r := Ratio{Denominator: len(members)}
			for _, u := range members {
				if effective[Day(target)][u.ID] {
					r.Numerator++
				}
			}
			return &r
		}
		c.D1 = retention(1)
		c.D7 = retention(7)
		c.D30 = retention(30)
		workdays, missingYear := workdayWindow(d)
		c.MissingCalendarYear = missingYear
		c.WorkdaysKnown = workdays != nil
		if c.WorkdaysKnown {
			c.WorkdayEnd = workdays[len(workdays)-1]
			c.WorkdaysMature = !d.Before(first) && c.WorkdayEnd < Day(today)
		}
		if c.WorkdaysMature {
			c.WorkdayUsers = len(members)
			for _, u := range members {
				n := 0
				for _, day := range workdays {
					if effective[day][u.ID] {
						n++
					}
				}
				c.WorkdayActiveDays += n
				c.WorkdayDistribution[n]++
			}
		}
		cohorts = append(cohorts, c)
	}
	return daily, cohorts
}
func (s *Store) contentHealth(ctx context.Context, out *Report, today time.Time) error {
	q := "SELECT COUNT(*) FROM question q JOIN `user` u ON u.id=q.user_id WHERE " + validQuestion + " AND " + eligible("u") + " AND NOT EXISTS(SELECT 1 FROM answer a WHERE a.question_id=q.id AND a.status=1 AND a.user_id<>q.user_id)"
	if e := s.DB.QueryRowContext(ctx, q).Scan(&out.Summary.Unanswered); e != nil {
		return e
	}
	var err error
	out.Summary.Reply24h, out.Summary.FirstReplyMedian, err = s.replyStats(ctx, today, false)
	return err
}

func (s *Store) helpHealth(ctx context.Context, today time.Time) *HelpHealth {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var h HelpHealth
	// Mirror Answer's unsolved filter: existing replies do not imply acceptance.
	q := "SELECT COUNT(*) FROM question q JOIN `user` u ON u.id=q.user_id WHERE " + publicHelp +
		" AND q.status=1 AND q.accepted_answer_id=0 AND " + eligible("u")
	if err := s.DB.QueryRowContext(ctx, q).Scan(&h.Unsolved); err != nil {
		return nil
	}
	if h.Unsolved == 0 {
		// A newly added column with only unclassified legacy posts is not evidence
		// of a zero backlog. Look for actual public, classified content first.
		q = "SELECT EXISTS(SELECT 1 FROM question q JOIN `user` u ON u.id=q.user_id WHERE " + validQuestion +
			" AND q.`show`=1 AND q.metar_kind<>'' AND " + eligible("u") + ")"
		var covered bool
		if err := s.DB.QueryRowContext(ctx, q).Scan(&covered); err != nil || !covered {
			return nil
		}
	}
	var err error
	h.Reply24h, h.FirstReplyMedian, err = s.replyStats(ctx, today, true)
	if err != nil {
		return nil
	}
	return &h
}

// Both series use the same seven mature publication days. Do not remove
// resolved or closed questions from the denominator after a successful reply.
func (s *Store) replyStats(ctx context.Context, today time.Time, helpOnly bool) (Ratio, *int64, error) {
	filter := validQuestion + " AND " + eligible("u")
	if helpOnly {
		filter += " AND " + publicHelp
	}
	q := "SELECT UNIX_TIMESTAMP(q.created_at),MIN(UNIX_TIMESTAMP(a.created_at)) FROM question q JOIN `user` u ON u.id=q.user_id " +
		"LEFT JOIN answer a ON a.question_id=q.id AND a.status=1 AND a.user_id<>q.user_id AND a.created_at>=q.created_at AND a.created_at<FROM_UNIXTIME(?) " +
		"WHERE q.created_at>=FROM_UNIXTIME(?) AND q.created_at<FROM_UNIXTIME(?) AND " + filter + " GROUP BY q.id,q.created_at LIMIT 50001"
	rows, err := s.DB.QueryContext(ctx, q, today.Unix(), today.AddDate(0, 0, -8).Unix(), today.AddDate(0, 0, -1).Unix())
	if err != nil {
		return Ratio{}, nil, err
	}
	defer rows.Close()
	var rate Ratio
	var delays []int64
	for rows.Next() {
		var created int64
		var reply *int64
		if err = rows.Scan(&created, &reply); err != nil {
			return Ratio{}, nil, err
		}
		rate.Denominator++
		if rate.Denominator > 50000 {
			return Ratio{}, nil, ErrLimit
		}
		if reply != nil {
			delta := *reply - created
			delays = append(delays, delta)
			if delta <= 86400 {
				rate.Numerator++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return Ratio{}, nil, err
	}
	return rate, quantile(delays, 50), nil
}

func (s *Store) conversion(ctx context.Context, out *Report, start, today time.Time) error {
	// Fixed seven-day cohort conversion, excluding cohorts that cannot yet mature.
	lower := start.Unix()
	if lower < out.StartedAt {
		lower = out.StartedAt
	}
	upper := today.AddDate(0, 0, -7).Unix()
	query := `SELECT COUNT(*),COALESCE(SUM(registered_at IS NOT NULL AND registered_at-first_seen<=604800),0) FROM metar_ops_visitor v WHERE existing_user=FALSE AND first_seen>=? AND first_seen<? AND (converted_user IS NULL OR EXISTS(SELECT 1 FROM ` + "`user`" + ` u WHERE u.id=v.converted_user AND ` + eligible("u") + `))`
	if upper > lower {
		if e := s.DB.QueryRowContext(ctx, query, lower, upper).Scan(&out.Conversion.Rate.Denominator, &out.Conversion.Rate.Numerator); e != nil {
			return e
		}
	}
	if e := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `user` u WHERE created_at>=FROM_UNIXTIME(?) AND created_at<FROM_UNIXTIME(?) AND "+eligible("u"), lower, today.Unix()).Scan(&out.Conversion.Registered); e != nil {
		return e
	}
	rows, e := s.DB.QueryContext(ctx, "SELECT v.registered_at-v.first_seen FROM metar_ops_visitor v JOIN `user` u ON u.id=v.converted_user WHERE v.registered_at>=? AND v.registered_at<? AND "+eligible("u")+" LIMIT 50001", lower, today.Unix())
	if e != nil {
		return e
	}
	defer rows.Close()
	delays := []int64{}
	for rows.Next() {
		var d int64
		if e = rows.Scan(&d); e != nil {
			return e
		}
		delays = append(delays, d)
	}
	if len(delays) > 50000 {
		return fmt.Errorf("%w: conversion", ErrLimit)
	}
	out.Conversion.Matched = len(delays)
	out.Conversion.Median = quantile(delays, 50)
	out.Conversion.P75 = quantile(delays, 75)
	return rows.Err()
}
