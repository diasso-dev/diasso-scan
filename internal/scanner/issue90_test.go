package scanner

import "testing"

// Issue #90: the official Parallel Python SDK (PyPI "parallel-web", imported as
// "parallel") was missed as a client call, while unrelated local or PyPI
// "parallel" modules must not be reported as Parallel calls.
func TestIssue90ParallelPythonSDK(t *testing.T) {
	// Quickstart snippet: Parallel client should be called-in-code.
	inv, _ := scanTree(t, map[string]string{
		"requirements.txt": "parallel-web\n",
		"main.py": "import os\n\n" +
			"from parallel import Parallel\n\n" +
			"client = Parallel(api_key=os.environ[\"PARALLEL_API_KEY\"])\n" +
			"found = client.search(\n" +
			"    objective=\"Find recent news about high-speed rail openings.\",\n" +
			"    search_queries=[\"high-speed rail new line opening\"],\n" +
			")\n" +
			"for hit in found.results:\n" +
			"    print(hit.title, hit.url)\n",
	})
	wantTiers(t, inv, map[string]string{"parallel": TierCalled})

	// AsyncParallel from the same module should also be called-in-code.
	inv, _ = scanTree(t, map[string]string{
		"requirements.txt": "parallel-web\n",
		"async_main.py": "from parallel import AsyncParallel\n\n" +
			"client = AsyncParallel()\n",
	})
	wantTiers(t, inv, map[string]string{"parallel": TierCalled})

	// Unrelated local or PyPI "parallel" module must not produce a Parallel row.
	inv, _ = scanTree(t, map[string]string{
		"main.py": "from parallel import run_all\n\n" +
			"run_all([1, 2, 3])\n",
	})
	if tierOf(inv, "parallel") != "" {
		t.Errorf("unrelated parallel module: got tier %q, want no row", tierOf(inv, "parallel"))
	}

	// Unrelated Parallel class from another library (e.g. joblib) must not match.
	inv, _ = scanTree(t, map[string]string{
		"jobs.py": "from joblib import Parallel, delayed\n\n" +
			"Parallel(n_jobs=2)(delayed(abs)(i) for i in [-1, -2])\n",
	})
	if tierOf(inv, "parallel") != "" {
		t.Errorf("joblib Parallel: got tier %q, want no row", tierOf(inv, "parallel"))
	}
}
