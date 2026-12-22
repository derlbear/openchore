package config

import (
	"fmt"
	"strings"

	"github.com/liftedkilt/openchore/internal/model"
)

func (m *merger) mergeRewards() error {
	for i, r := range m.cfg.Rewards {
		path, n := itemPath("rewards", i), nodeItem(m.cfg.node("rewards"), i)
		switch {
		case !m.idValid(r.ID):
			return fieldError(path+".id", "invalid_value")
		case !nameValid(r.Name):
			return fieldError(path+".name", "invalid_value")
		case r.Cost < 0 || (nodeField(n, "cost") != nil && r.Cost == 0):
			return fieldError(path+".cost", "invalid_value")
		case r.Stock < -1:
			return fieldError(path+".stock", "invalid_value")
		case !model.ValidPetAction(r.PetAction):
			return fieldError(path+".pet_action", "invalid_value")
		case r.PetAction == model.PetActionAccessory && !model.ValidPetItem(r.PetItem):
			return fieldError(path+".pet_item", "invalid_value")
		case r.PetAction == model.PetActionCharacter && model.PetCharacterName(r.PetItem) == "":
			return fieldError(path+".pet_item", "invalid_value")
		case r.PetItem != "" && r.PetAction != model.PetActionAccessory && r.PetAction != model.PetActionCharacter && nodeField(n, "pet_action") != nil:
			return fieldError(path+".pet_item", "invalid_value")
		case r.PetAction != "" && r.Shareable != nil && *r.Shareable:
			return fieldError(path+".shareable", "invalid_value")
		}
		var limitValues columns
		if r.Limits != nil {
			limitValues = columns{}
			if ln := nodeField(n, "limits"); nodeField(ln, "allowed_days") != nil {
				days, valid := validDays(r.Limits.AllowedDays)
				if !valid {
					return fieldError(path+".limits.allowed_days", "invalid_value")
				}
				mask := 0
				for _, d := range days {
					mask |= 1 << d
				}
				limitValues["weekday_mask"] = mask
			}
			for key, limit := range map[string]*int{"max_per_day": r.Limits.MaxPerDay, "max_per_week": r.Limits.MaxPerWeek} {
				if limit != nil {
					if *limit < 0 {
						return fieldError(path+".limits."+key, "invalid_value")
					}
					limitValues[key] = *limit
				}
			}
		}
		seen := map[string]bool{}
		for j, a := range r.Assignments {
			p := itemPath(path+".assignments", j)
			if !nameValid(a.AssignTo) {
				return fieldError(p+".assign_to", "invalid_value")
			}
			if !m.idValid(a.AssignToID) {
				return fieldError(p+".assign_to_id", "invalid_value")
			}
			if seen[strings.ToLower(a.AssignTo)] {
				return fieldError(p+".assign_to", "duplicate_entry")
			}
			seen[strings.ToLower(a.AssignTo)] = true
			if a.Cost != nil && *a.Cost <= 0 {
				return fieldError(p+".cost", "invalid_value")
			}
		}
		if !m.selected["rewards"] && !m.selected["farm"] {
			continue
		}
		// If a partial document omits pet_action, use the existing reward's class.
		section := "rewards"
		if r.PetAction != "" {
			section = "farm"
		} else if nodeField(n, "pet_action") == nil {
			var isPet bool
			if err := m.db.QueryRowContext(m.ctx, `SELECT EXISTS(SELECT 1 FROM rewards WHERE name=? COLLATE NOCASE AND pet_action<>'')`, r.Name).Scan(&isPet); err != nil {
				return err
			}
			if isPet {
				section = "farm"
			}
		}
		if !m.selected[section] {
			continue
		}
		id, ok, err := m.locate("rewards", path, r.ID, "name=? COLLATE NOCASE", r.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		values := columns{"name": r.Name}
		var currentAction, currentItem string
		var shareable bool
		if id > 0 {
			if err := m.db.QueryRowContext(m.ctx, "SELECT pet_action, pet_item, shareable FROM rewards WHERE id=?", id).
				Scan(&currentAction, &currentItem, &shareable); err != nil {
				return err
			}
		}
		action, item := currentAction, currentItem
		if nodeField(n, "pet_action") != nil {
			action = r.PetAction
			values["pet_action"] = action
		}
		if nodeField(n, "pet_item") != nil {
			item = r.PetItem
			values["pet_item"] = item
		}
		if id > 0 && (currentAction == "") != (action == "") {
			m.conflict(path+".pet_action", "protected_reward")
			continue
		}
		if r.Shareable != nil {
			shareable = *r.Shareable
			values["shareable"] = flag(shareable)
		}
		if (action != "" && shareable) || !validPetItemForAction(action, item) {
			m.conflict(path+".pet_item", "invalid_value")
			continue
		}
		withOptional(values, n, "description", "description", r.Description)
		withOptional(values, n, "icon", "icon", r.Icon)
		withOptional(values, n, "cost", "cost", int64(r.Cost))
		if sn := nodeField(n, "stock"); sn != nil {
			values["stock"] = nil
			if sn.Tag != "!!null" && !(m.startup && m.cfg.Origin == "" && r.Stock == 0) {
				values["stock"] = int64(r.Stock)
			}
		}
		if r.Active != nil {
			values["active"] = flag(*r.Active)
		}
		if id == 0 {
			if r.Cost <= 0 {
				return fieldError(path+".cost", "invalid_value")
			}
			if m.adminID == 0 {
				return fieldError(path, "admin_required")
			}
		}
		id, err = m.entity("rewards", path, id, r.ID, values, columns{"created_by": m.adminID})
		if err != nil {
			return err
		}
		if len(limitValues) > 0 {
			var existing bool
			if err := m.db.QueryRowContext(m.ctx, "SELECT EXISTS(SELECT 1 FROM family_reward_limits WHERE reward_id=?)", id).Scan(&existing); err != nil {
				return err
			}
			hasLimit := false
			for _, limit := range limitValues {
				hasLimit = hasLimit || limit != 0
			}
			if existing || hasLimit {
				if err := m.row("family_reward_limits", path+".limits", columns{"reward_id": id}, limitValues,
					columns{"weekday_mask": 0, "max_per_day": 0, "max_per_week": 0}); err != nil {
					return err
				}
			} else {
				m.report(path+".limits", "unchanged", "")
			}
		}
		for j, a := range r.Assignments {
			ap := itemPath(path+".assignments", j)
			userID, err := m.userID(a.AssignTo, a.AssignToID)
			if err != nil {
				return err
			}
			if userID == 0 {
				m.conflict(ap+".assign_to", "unknown_user")
				continue
			}
			fields := columns{}
			if a.Cost != nil || nodeField(nodeItem(nodeField(n, "assignments"), j), "cost") != nil {
				fields["custom_cost"] = optionalInt(a.Cost)
			}
			if err := m.row("reward_assignments", ap, columns{"reward_id": id, "user_id": userID}, fields, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func validPetItemForAction(action, item string) bool {
	switch action {
	case model.PetActionAccessory:
		return model.ValidPetItem(item)
	case model.PetActionCharacter:
		return model.PetCharacterName(item) != ""
	default:
		return item == ""
	}
}

func (m *merger) seedFarmRewards() error {
	if m.adminID == 0 {
		return fieldError("farm.enabled", "admin_required")
	}
	for _, r := range model.StarterPetRewards(true) {
		path := fmt.Sprintf("farm.starter.%s", r.PetAction)
		if r.PetItem != "" {
			path += "." + r.PetItem
		}
		var exists, nameTaken bool
		if err := m.db.QueryRowContext(m.ctx, `SELECT EXISTS(SELECT 1 FROM rewards WHERE pet_action=? AND pet_item=?),
			EXISTS(SELECT 1 FROM rewards WHERE name=? COLLATE NOCASE)`, r.PetAction, r.PetItem, r.Name).Scan(&exists, &nameTaken); err != nil {
			return err
		}
		if exists {
			continue
		}
		if nameTaken {
			m.conflict(path, "ambiguous_match")
			continue
		}
		_, err := m.entity("rewards", path, 0, 0, columns{
			"name": r.Name, "description": r.Description, "icon": r.Icon, "cost": r.Cost,
			"pet_action": r.PetAction, "pet_item": r.PetItem, "created_by": m.adminID,
		}, nil)
		if err != nil {
			return err
		}
	}
	return nil
}
