// Copyright The OpenTelemetry Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tracer

import (
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/trace"
)

// assert sampling using fallback sampler.
func TestSampleUsingFallbackSampler(t *testing.T) {
	fs := NewFallbackSampler(0.05)
	if fs.defaultSampler == nil {
		t.Fatal("missing default sampler")
	}
	if fs.quotaBalance != 1.0 {
		t.Fatalf("quota = %v, want 1.0", fs.quotaBalance)
	}

	sd := fs.ShouldSample(trace.SamplingParameters{})
	if sd.Decision != trace.RecordAndSample {
		t.Fatalf("decision = %v", sd.Decision)
	}
}

// assert that we only borrow 1 req/sec.
func TestBorrowOnePerSecond(t *testing.T) {
	fs := NewFallbackSampler(0.05)
	borrowed := fs.take(time.Unix(1500000000, 0), 1.0)

	// assert that borrowing one per second
	if !borrowed {
		t.Fatal("expected quota to be available")
	}

	borrowed = fs.take(time.Unix(1500000000, 0), 1.0)

	// assert that borrowing again is false during that second
	if borrowed {
		t.Fatal("quota should be exhausted")
	}

	borrowed = fs.take(time.Unix(1500000001, 0), 1.0)

	// assert that borrowing again in next second
	if !borrowed {
		t.Fatal("expected quota to be available")
	}
}

// assert that when elapsedTime is high quotaBalance should still be close to 1.
func TestBorrowWithLargeElapsedTime(t *testing.T) {
	fs := NewFallbackSampler(0.05)
	borrowed := fs.take(time.Unix(1500000000, 0), 1.0)

	// assert that borrowing one per second
	if !borrowed {
		t.Fatal("expected quota to be available")
	}

	// Increase the time by 9 seconds
	borrowed = fs.take(time.Unix(1500000009, 0), 1.0)
	if !borrowed {
		t.Fatal("expected quota to be available")
	}
	if fs.quotaBalance != 0.0 {
		t.Fatalf("quota = %v, want 0.0", fs.quotaBalance)
	}
}

// assert fallback sampling description.
func TestFallbackSamplerDescription(t *testing.T) {
	fs := NewFallbackSampler(0.05)
	s := fs.Description()
	if s != "FallbackSampler{fallback sampling with sampling config of 1 req/sec and 5% of additional requests}" {
		t.Fatalf("unexpected description: %s", s)
	}
}
