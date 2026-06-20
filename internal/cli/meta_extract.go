// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// PATCH: Hand-written bridge for the POST /meta-extraction endpoint, which
// postdates the spec this CLI was generated from. Mirrors the generated POST
// command shape (envelope, --select/--compact, --dry-run, --stdin). See
// .printing-press-patches.json (id: meta-extraction-command) — a regen against
// the current spec should supersede this file.

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
)

func newMetaExtractCmd(flags *rootFlags) *cobra.Command {
	var storeFile string
	var stdinBody bool

	cmd := &cobra.Command{
		Use:   "meta-extract <url>",
		Short: "Extract title, price, image, description and availability from a product URL without saving anything.",
		Long: "Preview what PriceBuddy would scrape from a URL without creating a product, store, or price record. " +
			"The server auto-matches a store config by domain; supply a store override with --store-file (a JSON object " +
			"with `settings` and/or `scrape_strategy`) to test a custom scrape strategy before saving it. " +
			"Requires an API token with the `meta-extraction:extract` ability.",
		Example: "  pricebuddy meta-extract https://example.com/product\n" +
			"  pricebuddy meta-extract https://example.com/product --store-file strategy.json --agent\n" +
			"  echo '{\"url\":\"https://example.com/p\"}' | pricebuddy meta-extract --stdin",
		Annotations: map[string]string{"pp:endpoint": "meta-extraction.extract", "pp:method": "POST", "pp:path": "/meta-extraction"},
		RunE: func(cmd *cobra.Command, args []string) error {
			// Bare invocation prints help instead of pflag's terse error.
			if !stdinBody && len(args) == 0 && !flags.dryRun {
				return cmd.Help()
			}

			path := "/meta-extraction"
			var body map[string]any
			if stdinBody {
				stdinData, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return fmt.Errorf("reading stdin: %w", err)
				}
				if err := json.Unmarshal(stdinData, &body); err != nil {
					return fmt.Errorf("parsing stdin JSON: %w", err)
				}
			} else {
				if len(args) == 0 && !flags.dryRun {
					return fmt.Errorf("required argument \"%s\" not set", "url")
				}
				body = map[string]any{}
				if len(args) > 0 {
					body["url"] = args[0]
				}
				if storeFile != "" {
					storeData, err := os.ReadFile(storeFile)
					if err != nil {
						return fmt.Errorf("reading --store-file: %w", err)
					}
					var store map[string]any
					if err := json.Unmarshal(storeData, &store); err != nil {
						return fmt.Errorf("parsing --store-file JSON: %w", err)
					}
					body["store"] = store
				}
			}

			c, err := flags.newClient()
			if err != nil {
				return err
			}
			data, statusCode, err := c.Post(cmd.Context(), path, body)
			if err != nil {
				return classifyAPIError(err, flags)
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				if flags.quiet {
					return nil
				}
				envelope := map[string]any{
					"action":   "post",
					"resource": "meta-extraction",
					"path":     path,
					"status":   statusCode,
					"success":  statusCode >= 200 && statusCode < 300,
				}
				if flags.dryRun {
					envelope["dry_run"] = true
					envelope["status"] = 0
					envelope["success"] = false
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
		},
	}
	cmd.Flags().StringVar(&storeFile, "store-file", "", "Path to a JSON file with a store override ({settings, scrape_strategy}) to test a custom scrape strategy")
	cmd.Flags().BoolVar(&stdinBody, "stdin", false, "Read the full request body as JSON from stdin")

	return cmd
}
