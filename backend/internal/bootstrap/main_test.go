package bootstrap_test

import (
	"os"
	"testing"

	"github.com/Vidal322/activity-library/internal/testutil"
)

func TestMain(m *testing.M) { os.Exit(testutil.Run(m)) }
