package model_test

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/RafaSG13/flare/internal/model"
)

func ExampleRun() {
	run := model.Run{
		Schema: model.SchemaV1,
		Meta: model.Meta{
			Date:  time.Date(2026, 1, 21, 9, 30, 15, 0, time.UTC),
			Label: "before",
		},
		Benchmarks: []model.Benchmark{{
			Name: "BenchmarkBuilder",
			Samples: []model.Sample{{
				Iterations: 1000000,
				Metrics: []model.Metric{
					{Name: model.MetricNsPerOp, Unit: "ns/op", Value: 1234},
					{Name: model.MetricAllocsPerOp, Value: 2},
				},
			}},
		}},
	}

	out, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		panic(err)
	}
	fmt.Println(string(out))

	// Output:
	// {
	//   "schema": "flare/v1",
	//   "meta": {
	//     "date": "2026-01-21T09:30:15Z",
	//     "label": "before"
	//   },
	//   "benchmarks": [
	//     {
	//       "name": "BenchmarkBuilder",
	//       "samples": [
	//         {
	//           "iterations": 1000000,
	//           "metrics": [
	//             {
	//               "name": "ns/op",
	//               "unit": "ns/op",
	//               "value": 1234
	//             },
	//             {
	//               "name": "allocs/op",
	//               "value": 2
	//             }
	//           ]
	//         }
	//       ]
	//     }
	//   ]
	// }
}
