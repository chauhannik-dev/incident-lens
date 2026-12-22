package investigation

import (
	"context"
	"testing"
)

func TestSampleEvaluation(t *testing.T) {
	rows, err := EvaluateFixtures(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Error != "" || !row.TopOne || !row.TopThree || row.TotalCitations == 0 ||
			row.ValidCitations != row.TotalCitations || row.ExpectedCitations != row.TotalCitations {
			t.Errorf("sample evaluation failed: %+v", row)
		}
	}
}
