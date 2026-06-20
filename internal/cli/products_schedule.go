// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// PATCH: Hand-written commands for the per-product schedule/notification fields
// (paused, refresh_interval, notify_in_stock) added to PUT /api/products/{id}
// after this CLI's spec was generated. The API requires `title` and `image` on
// every update, so each command does a read-modify-write: GET the product, then
// PUT the required fields plus the changed one. See .printing-press-patches.json
// (id: product-schedule-commands).

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// allowedRefreshIntervals mirrors ProductResource::REFRESH_INTERVALS on the
// server (seconds). The API validates against this exact set; we check locally
// to give a friendly error instead of a 422 round-trip.
var allowedRefreshIntervals = []int{300, 600, 900, 1800, 3600, 7200, 14400, 21600, 43200, 86400}

func isAllowedRefreshInterval(v int) bool {
	for _, a := range allowedRefreshIntervals {
		if a == v {
			return true
		}
	}
	return false
}

func refreshIntervalChoices() string {
	parts := make([]string, len(allowedRefreshIntervals))
	for i, v := range allowedRefreshIntervals {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ", ")
}

// mutateProductFields applies a partial change to a product. Because the API's
// UpdateProductRequest requires title and image on every PUT, it first reads the
// product to echo those fields back, then PUTs them alongside the changes.
func mutateProductFields(ctx context.Context, flags *rootFlags, idArg string, changes map[string]any) (json.RawMessage, int, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, 0, err
	}
	path := replacePathParam("/products/{id}", "id", idArg)

	current, err := c.GetNoCache(ctx, path, nil)
	if err != nil {
		return nil, 0, classifyAPIError(err, flags)
	}
	var wrap struct {
		Data struct {
			Title string `json:"title"`
			Image string `json:"image"`
		} `json:"data"`
	}
	if err := json.Unmarshal(current, &wrap); err != nil {
		return nil, 0, fmt.Errorf("parsing product %s: %w", idArg, err)
	}

	body := map[string]any{
		"title": wrap.Data.Title,
		"image": wrap.Data.Image,
	}
	for k, v := range changes {
		body[k] = v
	}

	data, status, err := c.PutWithParams(ctx, path, map[string]string{}, body)
	if err != nil {
		return nil, 0, classifyAPIError(err, flags)
	}
	return data, status, nil
}

// emitMutationEnvelope renders a mutation result in the same agent-friendly
// shape the generated mutate commands use (envelope for JSON/agent/piped output,
// raw body otherwise), honouring --select/--compact.
func emitMutationEnvelope(cmd *cobra.Command, flags *rootFlags, action, resource, path string, status int, data json.RawMessage) error {
	if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
		if flags.quiet {
			return nil
		}
		envelope := map[string]any{
			"action":   action,
			"resource": resource,
			"path":     path,
			"status":   status,
			"success":  status >= 200 && status < 300,
		}
		filtered := data
		if flags.selectFields != "" {
			filtered = filterFields(filtered, flags.selectFields)
		} else if flags.compact {
			filtered = compactFields(filtered)
		}
		if len(filtered) > 0 {
			var parsed any
			if err := json.Unmarshal(filtered, &parsed); err == nil {
				envelope["data"] = parsed
			}
		}
		envelopeJSON, err := json.Marshal(envelope)
		if err != nil {
			return err
		}
		return printOutput(cmd.OutOrStdout(), json.RawMessage(envelopeJSON), true)
	}
	return printOutputWithFlags(cmd.OutOrStdout(), data, flags)
}

func newProductsPauseCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "pause <id>",
		Short:       "Pause price checks for a product (skips it in the global schedule and any custom interval).",
		Example:     "  pricebuddy products pause 12",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"pp:method": "PUT", "pp:path": "/products/{id}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			data, status, err := mutateProductFields(cmd.Context(), flags, args[0], map[string]any{"paused": true})
			if err != nil {
				return err
			}
			return emitMutationEnvelope(cmd, flags, "put", "products", replacePathParam("/products/{id}", "id", args[0]), status, data)
		},
	}
}

func newProductsResumeCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "resume <id>",
		Short:       "Resume price checks for a paused product.",
		Example:     "  pricebuddy products resume 12",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"pp:method": "PUT", "pp:path": "/products/{id}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			data, status, err := mutateProductFields(cmd.Context(), flags, args[0], map[string]any{"paused": false})
			if err != nil {
				return err
			}
			return emitMutationEnvelope(cmd, flags, "put", "products", replacePathParam("/products/{id}", "id", args[0]), status, data)
		},
	}
}

func newProductsSetIntervalCmd(flags *rootFlags) *cobra.Command {
	var clear bool
	cmd := &cobra.Command{
		Use:   "set-interval <id> <seconds>",
		Short: "Set how often a product is checked, in seconds, or --clear to follow the global schedule.",
		Long: "Set a custom per-product check interval in seconds. Allowed values: " + refreshIntervalChoices() + ". " +
			"Use --clear to remove the custom interval so the product follows the global fetch schedule.",
		Example: "  pricebuddy products set-interval 12 3600\n" +
			"  pricebuddy products set-interval 12 --clear",
		Annotations: map[string]string{"pp:method": "PUT", "pp:path": "/products/{id}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if !clear && len(args) < 2 {
				return usageErr(fmt.Errorf("a value in seconds (or --clear) is required"))
			}
			var changes map[string]any
			if clear {
				changes = map[string]any{"refresh_interval": nil}
			} else {
				seconds, err := strconv.Atoi(strings.TrimSpace(args[1]))
				if err != nil {
					return usageErr(fmt.Errorf("interval must be an integer number of seconds: %q", args[1]))
				}
				if !isAllowedRefreshInterval(seconds) {
					return usageErr(fmt.Errorf("interval %d not allowed; choose one of: %s (or --clear)", seconds, refreshIntervalChoices()))
				}
				changes = map[string]any{"refresh_interval": seconds}
			}
			if dryRunOK(flags) {
				return nil
			}
			data, status, err := mutateProductFields(cmd.Context(), flags, args[0], changes)
			if err != nil {
				return err
			}
			return emitMutationEnvelope(cmd, flags, "put", "products", replacePathParam("/products/{id}", "id", args[0]), status, data)
		},
	}
	cmd.Flags().BoolVar(&clear, "clear", false, "Clear the custom interval and follow the global schedule")
	return cmd
}

func newProductsNotifyInStockCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "notify-in-stock <id> <on|off>",
		Short:       "Toggle back-in-stock notifications for a product.",
		Example:     "  pricebuddy products notify-in-stock 12 on",
		Args:        cobra.ExactArgs(2),
		Annotations: map[string]string{"pp:method": "PUT", "pp:path": "/products/{id}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			on, err := parseOnOff(args[1])
			if err != nil {
				return usageErr(err)
			}
			if dryRunOK(flags) {
				return nil
			}
			data, status, err := mutateProductFields(cmd.Context(), flags, args[0], map[string]any{"notify_in_stock": on})
			if err != nil {
				return err
			}
			return emitMutationEnvelope(cmd, flags, "put", "products", replacePathParam("/products/{id}", "id", args[0]), status, data)
		},
	}
}

// parseOnOff accepts on/off/true/false/1/0/yes/no (case-insensitive).
func parseOnOff(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "on", "true", "1", "yes", "y":
		return true, nil
	case "off", "false", "0", "no", "n":
		return false, nil
	}
	return false, fmt.Errorf("expected on or off, got %q", s)
}
