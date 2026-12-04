package cmd

import (
	"context"
	"strings"

	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/workitemfields"
)

// bugTransitionRequiredFieldsCompat is set on +bug-transition --dry-run when
// required_field_ids is present (#422): required_fields used to be a bare id
// string array and is now an object array. This is a breaking change.
const bugTransitionRequiredFieldsCompat = "breaking: required_fields is now an object array {fieldId,name,format,flag}; scripts that parsed it as a string array must read required_field_ids (bare id list)"

// bugTransitionRequiredField is one profile bug_transition_required id expanded
// for +bug-transition --dry-run (#422): fieldId plus the Chinese name / format
// from the type field config and the named CLI flag that fills it.
type bugTransitionRequiredField struct {
	FieldID string `json:"fieldId"`
	Name    string `json:"name,omitempty"`
	Format  string `json:"format,omitempty"`
	Flag    string `json:"flag,omitempty"`
}

// enrichBugTransitionRequiredFields turns bare field ids into objects with
// name/format/flag. Names come from GET .../projects/{space}/workitemTypes/{type}/fields
// (the same path as `yunxiao workitem fields`); the path without /projects/{space}
// 404s and is not used. flagNameFor maps a field id to a named flag (empty when
// there is none). On a fields GET failure the objects still carry fieldId and
// flag; enrichNote explains how to inspect the config. This never fails the
// dry-run.
func enrichBugTransitionRequiredFields(ctx context.Context, c *client.Client, spaceID, typeID string, requiredIDs []string, flagNameFor func(string) string) (details []bugTransitionRequiredField, enrichNote string) {
	details = make([]bugTransitionRequiredField, 0, len(requiredIDs))
	byID := map[string]workitemfields.Field{}
	spaceID, typeID = strings.TrimSpace(spaceID), strings.TrimSpace(typeID)
	if spaceID == "" || typeID == "" {
		enrichNote = "space_id / type_id unavailable; listed fieldId and flag only. Inspect with: yunxiao workitem fields"
	} else {
		fields, err := fetchWorkitemFieldConfigForError(ctx, c, spaceID, typeID)
		inspect := "yunxiao workitem fields --space-id " + spaceID + " --type-id " + typeID
		switch {
		case err != nil:
			enrichNote = "field names unavailable (" + precheckSkipReason(err) + "); listed fieldId and flag only. Inspect with: " + inspect
		case len(fields) == 0:
			enrichNote = "field config returned no fields; listed fieldId and flag only. Inspect with: " + inspect
		default:
			for _, f := range fields {
				if strings.TrimSpace(f.ID) != "" {
					byID[f.ID] = f
				}
			}
		}
	}
	for _, fid := range requiredIDs {
		entry := bugTransitionRequiredField{FieldID: fid}
		if f, ok := byID[fid]; ok {
			name := strings.TrimSpace(f.Name)
			if name == "" {
				name = strings.TrimSpace(f.DisplayName)
			}
			entry.Name = name
			entry.Format = f.Format
		}
		if flag := flagNameFor(fid); flag != "" && flag != fid {
			entry.Flag = flag
		}
		details = append(details, entry)
	}
	return details, enrichNote
}

// bugTransitionTypeID prefers the item's workitemTypeId, else profile.bug_type_id.
func bugTransitionTypeID(item map[string]any, fallback string) string {
	if id := strings.TrimSpace(workitemTypeID(item)); id != "" {
		return id
	}
	return strings.TrimSpace(fallback)
}
