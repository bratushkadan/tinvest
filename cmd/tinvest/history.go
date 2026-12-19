package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"tinvest"
)

type historyOptions struct {
	allTime, redact bool
	kind            string
	types           []tinvest.OperationType
}

var typeName = regexp.MustCompile("^[A-Z][A-Z0-9_]*$")

func (o *historyOptions) addTypes(value string) error {
	for _, part := range strings.Split(value, ",") {
		name := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(part)), "OPERATION_TYPE_")
		if !typeName.MatchString(name) {
			return fmt.Errorf("некорректный тип операции %q", part)
		}
		typ := tinvest.OperationType("OPERATION_TYPE_" + name)
		if !slices.Contains(o.types, typ) {
			o.types = append(o.types, typ)
		}
	}
	return nil
}

func loadHistory(ctx context.Context, c *tinvest.Client, id string, from, to time.Time, types []tinvest.OperationType) ([]tinvest.Operation, error) {
	var result []tinvest.Operation
	for {
		end := from.Add(360 * 24 * time.Hour)
		if !end.Before(to) || to.Sub(end) <= time.Nanosecond {
			end = to
		}
		rows, err := c.GetOperations(ctx, id, from, end, types...)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if len(types) == 0 || slices.Contains(types, row.Type) {
				result = append(result, row)
			}
		}
		if end.Equal(to) {
			return result, nil
		}
		from = end.Add(time.Nanosecond)
	}
}

// Allow only non-monetary fields, including in nested tax rows.
func redactHistory(v any) {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			redactHistory(item)
		}
	case map[string]any:
		for k, item := range x {
			switch k {
			case "accounts", "items", "taxes", "unmatchedTaxes":
				redactHistory(item)
			case "account", "date", "id", "parentOperationId", "type", "ticker", "instrumentUid", "figi", "currency", "destination":
			default:
				delete(x, k)
			}
		}
	}
}

func writeReport(w io.Writer, path string, result any, redact bool) error {
	if redact {
		b, err := json.Marshal(result)
		if err != nil {
			return err
		}
		var safe any
		if err = json.Unmarshal(b, &safe); err != nil {
			return err
		}
		redactHistory(safe)
		result = safe
	}
	encode := func(dst io.Writer) error {
		enc := json.NewEncoder(dst)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}
	if path == "" {
		return encode(w)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = encode(f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}
