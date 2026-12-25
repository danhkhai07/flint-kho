package config

import (
	"bytes"
	"encoding/json"
)

// Garage is what repairing vehicles adds.
type Garage struct {
	VehicleTypes      []VehicleType `json:"vehicleTypes"`
	Makes             Makes         `json:"makes"` // to choose from; others can be typed in
	Bays              []string      `json:"bays"`
	Technicians       []string      `json:"technicians"` // with everyone whose account may repair but not receive vehicles
	Advisers          []string      `json:"advisers"`    // everyone whose account may receive vehicles
	Commission        float64       `json:"commission"`  // of the labour, in percent
	Origins           []string      `json:"origins"`     // of parts
	RepairIssueReason string        `json:"repairIssueReason"`
	RemindDays        float64       `json:"remindDays"` // how long before a service is due the customer is told
	OpenFrom          float64       `json:"openFrom"`
	OpenTo            float64       `json:"openTo"`
	DeliverTerms      string        `json:"deliverTerms"`
	Booking           Booking       `json:"booking"`
}

// Booking is what customers may do through the public link.
type Booking struct {
	On     bool    `json:"on"`
	Days   float64 `json:"days"`   // how far ahead
	Notice float64 `json:"notice"` // hours between booking and coming, at least
	AtOnce float64 `json:"atOnce"` // vehicles at the same time; 0 is one for each bay
	Closed []int   `json:"closed"` // days of the week without work, Sunday is 0
	Note   string  `json:"note"`   // shown to the customer
}

// Room is how many vehicles the garage works on at the same time.
func (g *Garage) Room() int {
	if g.Booking.AtOnce > 0 {
		return int(g.Booking.AtOnce)
	}
	if len(g.Bays) > 0 {
		return len(g.Bays)
	}
	return 3
}

// VehicleType is a kind of vehicle, with how soon it should come back for service.
type VehicleType struct {
	ID         string  `json:"id"`
	Label      string  `json:"label"`
	NextKM     float64 `json:"next_km"`
	NextMonths float64 `json:"next_months"`
}

// Make is a manufacturer with its models, for one type of vehicle.
type Make struct {
	Type   string   `json:"type"`
	Name   string   `json:"name"`
	Models []string `json:"models"`
}

// Makes are written in the file as {"car": {"Toyota": ["Vios"]}}. The order counts: people look for what is common first.
type Makes []Make

func (m *Makes) UnmarshalJSON(raw []byte) error {
	if raw = bytes.TrimSpace(raw); len(raw) == 0 || raw[0] != '{' {
		return json.Unmarshal(raw, (*[]Make)(m))
	}
	out := Makes{}
	err := inOrder(raw, func(kind string, names json.RawMessage) error {
		return inOrder(names, func(name string, raw json.RawMessage) error {
			models := []string{}
			err := json.Unmarshal(raw, &models)
			out = append(out, Make{kind, name, models})
			return err
		})
	})
	*m = out
	return err
}

// inOrder reads the fields of an object as they are written.
func inOrder(raw json.RawMessage, do func(key string, value json.RawMessage) error) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, err := d.Token(); err != nil {
		return err
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name, _ := key.(string)
		if err := do(name, value); err != nil {
			return err
		}
	}
	return nil
}
