package t400

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/device"
)

type Comparison struct {
	Profile    string `json:"profile"`
	Match      bool   `json:"match"`
	Mismatches int    `json:"mismatches"`
	Items      []Item `json:"items"`
}

type Item struct {
	Item   string `json:"item"`
	Car    string `json:"car"`
	Tested string `json:"tested"`
	OK     bool   `json:"ok"`
}

type limitedBuffer struct{ data bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > 16384 {
		return 0, errors.New("unexpected T400 report size")
	}
	return b.data.Write(p)
}

var errReport = errors.New("the T400 comparison was incomplete or disagreed with the USB check. Check the head unit again")

func Compare(ctx context.Context, pwsh string, car device.Status) (*Comparison, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var output limitedBuffer
	if err := invoke(ctx, pwsh, "", compatibility, car.Profile, &output); err != nil {
		return nil, err
	}
	return parse(output.data.Bytes(), car)
}

func parse(data []byte, car device.Status) (*Comparison, error) {
	var result Comparison
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&result) != nil || dec.Decode(new(any)) != io.EOF || result.Profile == "" || result.Match != car.Compatible || result.Mismatches != len(car.Issues) {
		return nil, errReport
	}
	// Cross-check every observation and never allow script output to grant
	// compatibility. Only expected fields may reach the report or user interface.
	observed := map[string]string{"screen": car.Profile.Screen}
	for k, v := range car.Profile.Properties {
		observed[k] = v
	}
	for k, present := range car.Profile.Packages {
		value := "missing"
		if present {
			value = "present"
		}
		observed["app "+k] = value
	}
	mismatches := 0
	for _, field := range result.Items {
		value, ok := observed[field.Item]
		if !ok || value != field.Car || field.Tested == "" || field.OK != (field.Car == field.Tested) {
			return nil, errReport
		}
		delete(observed, field.Item)
		if !field.OK {
			mismatches++
		}
	}
	if len(observed) != 0 || result.Mismatches != mismatches || result.Match != (mismatches == 0) {
		return nil, errReport
	}
	return &result, nil
}
