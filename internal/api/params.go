package api

import (
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"rainy/internal/listening"
)

type paramKind string

const (
	kindText     paramKind = "string"
	kindFlag     paramKind = "boolean"
	kindEnum     paramKind = "enum"
	kindInteger  paramKind = "integer"
	kindNumber   paramKind = "number"
	kindList     paramKind = "list"
	kindTimeZone paramKind = "timezone"
	kindPeriod   paramKind = "period"
)

// param is a query parameter of /api/v1.
type param struct {
	name     string
	kind     paramKind
	values   []string // of an enum
	anyCase  bool
	lo, hi   int64 // of a number; a list takes at most hi entries
	required bool
}

func (p param) declare(e *endpoint) { e.query = append(e.query, p) }

func (p param) need() param {
	p.required = true
	return p
}

func text(name string) param     { return param{name: name, kind: kindText} }
func flag(name string) param     { return param{name: name, kind: kindFlag} }
func timeZone(name string) param { return param{name: name, kind: kindTimeZone} }
func period(name string) param   { return param{name: name, kind: kindPeriod} }

func integer(name string, lo, hi int64) param {
	return param{name: name, kind: kindInteger, lo: lo, hi: hi}
}

func number(name string, lo, hi int64) param {
	return param{name: name, kind: kindNumber, lo: lo, hi: hi}
}

func list(name string, most int64) param { return param{name: name, kind: kindList, hi: most} }

func oneOf(name string, values ...string) param {
	return param{name: name, kind: kindEnum, values: values}
}

// oneOfAnyCase is for the parameters whose case the old /api ignores as well.
func oneOfAnyCase(name string, values ...string) param {
	return param{name: name, kind: kindEnum, values: values, anyCase: true}
}

// value returns the one value among those given for the parameter, in the form the handlers read, or "" without any.
func (p param) value(given []string) (string, error) {
	if p.kind == kindList {
		return p.entries(given)
	}
	given = slices.DeleteFunc(slices.Clone(given), func(v string) bool {
		return v == "" || p.kind != kindText && strings.TrimSpace(v) == ""
	})
	switch {
	case len(given) == 0:
		return "", nil
	case len(given) > 1:
		return "", badRequest("%s may be given only once", p.name)
	case p.kind == kindText:
		return given[0], nil
	}
	v := strings.TrimSpace(given[0])
	switch p.kind {
	case kindFlag:
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			return "true", nil
		case "0", "false", "no", "off":
			return "false", nil
		}
		return "", badRequest("%s must be true or false", p.name)
	case kindEnum:
		if p.anyCase {
			v = strings.ToLower(v)
		}
		if slices.Contains(p.values, v) {
			return v, nil
		}
		if len(p.values) == 1 {
			return "", badRequest("%s must be %s", p.name, p.values[0])
		}
		return "", badRequest("%s must be one of %s", p.name, strings.Join(p.values, ", "))
	case kindInteger:
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= p.lo && n <= p.hi {
			return v, nil
		}
		return "", badRequest("%s must be an integer %s", p.name, p.bounds())
	case kindNumber:
		if n, err := strconv.ParseFloat(v, 64); err == nil && n >= float64(p.lo) && n <= float64(p.hi) {
			return v, nil
		}
		return "", badRequest("%s must be a number %s", p.name, p.bounds())
	case kindTimeZone:
		if _, err := listening.ParseLocation(v); err == nil {
			return v, nil
		}
		return "", badRequest("%s must be a time zone name such as Europe/Berlin", p.name)
	case kindPeriod:
		if listening.ValidPeriod(v) {
			return v, nil
		}
		return "", badRequest("%s must be 7d, 30d, 90d, 12m, all, a year as YYYY or a month as YYYY-MM", p.name)
	}
	return "", badRequest("%s is not supported", p.name)
}

func (p param) bounds() string {
	lo := strconv.FormatInt(p.lo, 10)
	if p.hi == math.MaxInt64 {
		return "of at least " + lo
	}
	return "from " + lo + " to " + strconv.FormatInt(p.hi, 10)
}

func (p param) entries(given []string) (string, error) {
	var ids []string
	for id := range strings.SplitSeq(strings.Join(given, ","), ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	if int64(len(ids)) > p.hi {
		return "", badRequest("%s may hold at most %d entries", p.name, p.hi)
	}
	return strings.Join(ids, ","), nil
}

func paging(maxLimit int64) inputs {
	return inputs{integer("offset", 0, math.MaxInt32), integer("limit", 1, maxLimit)}
}

func ordering() param { return oneOfAnyCase("order", "asc", "desc") }

func sorting(fields []string) inputs {
	return inputs{oneOf("sort", fields...), ordering(), integer("seed", 1, math.MaxUint32)}
}

func years() inputs { return inputs{integer("fromYear", 1, 9999), integer("toYear", 1, 9999)} }

func libraryID() param { return integer("libraryId", 1, math.MaxInt64) }

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}
