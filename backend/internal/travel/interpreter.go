package travel

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"supersub/internal/store"
)

var (
	isoDatePattern     = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	relativePattern    = regexp.MustCompile(`(?i)\b(today|yesterday|tomorrow)\b`)
	monthDatePattern   = regexp.MustCompile(`(?i)\b(january|february|march|april|may|june|july|august|september|october|november|december|jan|feb|mar|apr|jun|jul|aug|sep|sept|oct|nov|dec)\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(\d{4}))?\b`)
	timePattern        = regexp.MustCompile(`(?i)\b(\d{1,2})(?::([0-5]\d))?\s*(a\.?m\.?|p\.?m\.?|in (?:the )?morning|in (?:the )?afternoon|in (?:the )?evening|at night)\b|\b([01]?\d|2[0-3]):([0-5]\d)\b`)
	destinationPattern = regexp.MustCompile(`(?i)\bto\s+([a-z][a-z .'-]*)`)
	routePattern       = regexp.MustCompile(`(?i)\bfrom\s+([a-z][a-z .'-]*?)\s+to\s+[a-z]`)
	dutyPattern        = regexp.MustCompile(`(?i)\b(?:attended|attending|for|purpose was)\s+([^.;!?]+)`)
)

type parsedDate struct {
	index int
	date  string
}

var monthNumbers = map[string]time.Month{
	"jan": time.January, "january": time.January,
	"feb": time.February, "february": time.February,
	"mar": time.March, "march": time.March,
	"apr": time.April, "april": time.April,
	"may": time.May,
	"jun": time.June, "june": time.June,
	"jul": time.July, "july": time.July,
	"aug": time.August, "august": time.August,
	"sep": time.September, "sept": time.September, "september": time.September,
	"oct": time.October, "october": time.October,
	"nov": time.November, "november": time.November,
	"dec": time.December, "december": time.December,
}

func Interpret(text, defaultStation string, now time.Time, location *time.Location) store.TravelEntry {
	entry := store.TravelEntry{
		SourceText:       strings.TrimSpace(text),
		DepartureStation: strings.TrimSpace(defaultStation),
		MissingFields:    []string{},
	}
	dates := parseDates(text, now, location)
	if len(dates) > 0 {
		entry.TravelDate = dates[0]
	}
	if len(dates) > 1 {
		entry.ReturnDate = dates[1]
	}

	times := parseTimes(text)
	if len(times) > 0 {
		entry.DepartureTime = times[0]
	}
	if len(times) > 1 {
		entry.ReturnTime = times[1]
	}

	if match := destinationPattern.FindStringSubmatch(text); len(match) > 1 {
		entry.Destination = cleanDestination(match[1])
	}
	if match := routePattern.FindStringSubmatch(text); len(match) > 1 {
		entry.DepartureStation = cleanText(match[1])
	}
	if match := dutyPattern.FindStringSubmatch(text); len(match) > 1 {
		entry.NatureOfDuties = cleanDuty(match[1])
	}
	return entry
}

func MissingFields(entry store.TravelEntry, location *time.Location) []string {
	missing := []string{}
	if !validDate(entry.TravelDate) {
		missing = append(missing, "travelDate")
	}
	if !validTime(entry.DepartureTime) {
		missing = append(missing, "departureTime")
	}
	if !validTime(entry.ReturnTime) {
		missing = append(missing, "returnTime")
	}
	if strings.TrimSpace(entry.DepartureStation) == "" {
		missing = append(missing, "departureStation")
	}
	if strings.TrimSpace(entry.Destination) == "" {
		missing = append(missing, "destination")
	}
	if strings.TrimSpace(entry.NatureOfDuties) == "" {
		missing = append(missing, "natureOfDuties")
	}
	if validDate(entry.TravelDate) && validTime(entry.DepartureTime) && validTime(entry.ReturnTime) {
		if err := CalculateDuration(&entry, location); err != nil {
			missing = append(missing, "returnDate")
		}
	}
	return missing
}

func CalculateDuration(entry *store.TravelEntry, location *time.Location) error {
	entry.DurationMinutes = nil
	if !validDate(entry.TravelDate) || !validTime(entry.DepartureTime) || !validTime(entry.ReturnTime) {
		return fmt.Errorf("a valid travel date and departure and return times are required")
	}
	endDate := entry.ReturnDate
	if endDate == "" {
		endDate = entry.TravelDate
	}
	if !validDate(endDate) {
		return fmt.Errorf("return date is invalid")
	}
	startDate, err := time.ParseInLocation("2006-01-02", entry.TravelDate, location)
	if err != nil {
		return fmt.Errorf("departure date is invalid")
	}
	startTime, err := time.Parse("15:04", entry.DepartureTime)
	if err != nil {
		return fmt.Errorf("departure time is invalid")
	}
	endBase, err := time.ParseInLocation("2006-01-02", endDate, location)
	if err != nil {
		return fmt.Errorf("return date is invalid")
	}
	endTime, err := time.Parse("15:04", entry.ReturnTime)
	if err != nil {
		return fmt.Errorf("return time is invalid")
	}
	start := time.Date(startDate.Year(), startDate.Month(), startDate.Day(),
		startTime.Hour(), startTime.Minute(), 0, 0, location)
	end := time.Date(endBase.Year(), endBase.Month(), endBase.Day(),
		endTime.Hour(), endTime.Minute(), 0, 0, location)
	duration := int(end.Sub(start).Minutes())
	if duration <= 0 {
		return fmt.Errorf("return time must be after departure; provide a return date for overnight travel")
	}
	entry.DurationMinutes = &duration
	return nil
}

func parseDates(text string, now time.Time, location *time.Location) []string {
	localNow := now.In(location)
	found := []parsedDate{}
	for _, index := range isoDatePattern.FindAllStringIndex(text, -1) {
		value := text[index[0]:index[1]]
		if _, err := time.Parse("2006-01-02", value); err == nil {
			found = append(found, parsedDate{index: index[0], date: value})
		}
	}
	for _, index := range relativePattern.FindAllStringIndex(text, -1) {
		word := strings.ToLower(text[index[0]:index[1]])
		delta := 0
		switch word {
		case "yesterday":
			delta = -1
		case "tomorrow":
			delta = 1
		}
		found = append(found, parsedDate{
			index: index[0],
			date:  localNow.AddDate(0, 0, delta).Format("2006-01-02"),
		})
	}
	for _, match := range monthDatePattern.FindAllStringSubmatchIndex(text, -1) {
		monthWord := strings.ToLower(text[match[2]:match[3]])
		day, err := strconv.Atoi(text[match[4]:match[5]])
		if err != nil || day < 1 || day > 31 {
			continue
		}
		year := localNow.Year()
		if match[6] >= 0 {
			year, err = strconv.Atoi(text[match[6]:match[7]])
			if err != nil {
				continue
			}
		}
		month := monthNumbers[monthWord]
		candidate := time.Date(year, month, day, 0, 0, 0, 0, location)
		if candidate.Month() != month || candidate.Day() != day {
			continue
		}
		found = append(found, parsedDate{index: match[0], date: candidate.Format("2006-01-02")})
	}
	unique := []parsedDate{}
	seen := map[int]bool{}
	for _, item := range found {
		if !seen[item.index] {
			unique = append(unique, item)
			seen[item.index] = true
		}
	}
	sort.Slice(unique, func(i, j int) bool { return unique[i].index < unique[j].index })
	dates := []string{}
	for _, item := range unique {
		dates = append(dates, item.date)
	}
	return dates
}

func parseTimes(text string) []string {
	matches := timePattern.FindAllStringSubmatch(text, -1)
	times := []string{}
	for _, match := range matches {
		hourText, minuteText, suffix := match[1], match[2], strings.ToLower(strings.ReplaceAll(match[3], ".", ""))
		if match[4] != "" {
			hourText, minuteText, suffix = match[4], match[5], ""
		}
		hour, err := strconv.Atoi(hourText)
		if err != nil {
			continue
		}
		minute := 0
		if minuteText != "" {
			minute, err = strconv.Atoi(minuteText)
			if err != nil {
				continue
			}
		}
		if suffix == "am" || suffix == "pm" {
			if hour < 1 || hour > 12 {
				continue
			}
			if suffix == "am" && hour == 12 {
				hour = 0
			}
			if suffix == "pm" && hour != 12 {
				hour += 12
			}
		} else if suffix != "" {
			switch suffix {
			case "in the morning", "in morning":
				if hour < 1 || hour > 12 {
					continue
				}
				if hour == 12 {
					hour = 0
				}
			case "in the afternoon", "in afternoon", "in the evening", "in evening", "at night":
				if hour < 1 || hour > 12 {
					continue
				}
				if hour != 12 {
					hour += 12
				}
			}
		}
		if hour > 23 || minute > 59 {
			continue
		}
		times = append(times, fmt.Sprintf("%02d:%02d", hour, minute))
	}
	return times
}

func validDate(value string) bool {
	parsed, err := time.Parse("2006-01-02", value)
	return err == nil && parsed.Format("2006-01-02") == value
}

func validTime(value string) bool {
	parsed, err := time.Parse("15:04", value)
	return err == nil && parsed.Format("15:04") == value
}

func cleanText(value string) string {
	return strings.Join(strings.Fields(strings.Trim(value, " \t\r\n,.-")), " ")
}

func cleanDuty(value string) string {
	value = cleanText(value)
	lower := strings.ToLower(value)
	for _, stop := range []string{" yesterday", " today", " tomorrow", " from ", " departing ", " returned "} {
		if index := strings.Index(lower, stop); index >= 0 {
			value = strings.TrimSpace(value[:index])
			lower = strings.ToLower(value)
		}
	}
	return value
}

func cleanDestination(value string) string {
	value = cleanText(value)
	words := strings.Fields(value)
	stops := map[string]bool{
		"on": true, "yesterday": true, "today": true, "tomorrow": true,
		"from": true, "for": true, "and": true, "departing": true,
		"leaving": true, "at": true,
	}
	for i, word := range words {
		if stops[strings.ToLower(strings.Trim(word, ",."))] {
			return strings.Join(words[:i], " ")
		}
	}
	return strings.Join(words, " ")
}
