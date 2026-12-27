package detect

import (
	"strings"
	"testing"
)

func TestDetectApache(t *testing.T) {
	content := `// Copyright 2024 Example
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.

package main
`
	det := DetectLicense(content)
	if !det.Detected {
		t.Fatal("Apache header not detected")
	}
	if det.SPDX != "Apache-2.0" {
		t.Errorf("SPDX = %q, want Apache-2.0", det.SPDX)
	}
	if det.Name != "Apache License 2.0" {
		t.Errorf("Name = %q", det.Name)
	}
	if det.Prefix != "//" {
		t.Errorf("Prefix = %q", det.Prefix)
	}
	if det.Lines != 4 {
		t.Errorf("Lines = %d, want 4", det.Lines)
	}
}

func TestDetectMITBlockAndStrip(t *testing.T) {
	content := `/* MIT License
 *
 * Permission is hereby granted, free of charge, to any person obtaining a copy
 * of this software and associated documentation files.
 */
#include <stdio.h>
int main(void) { return 0; }
`
	det := DetectLicense(content)
	if !det.Detected || det.SPDX != "MIT" {
		t.Fatalf("MIT not detected: %+v", det)
	}
	stripped := ApplyLicense(content, det, LicenseStrip)
	if !strings.HasPrefix(stripped, "#include") {
		t.Fatalf("strip left unexpected content: %q", stripped)
	}
	if strings.Contains(stripped, "MIT License") {
		t.Error("strip did not remove the header")
	}
}

func TestCollapseUsesCommentPrefix(t *testing.T) {
	hashContent := "#!/usr/bin/env python3\n# SPDX-License-Identifier: MIT\n# Copyright Example\n\nprint('hi')\n"
	det := DetectLicense(hashContent)
	if !det.Detected || det.SPDX != "MIT" {
		t.Fatalf("SPDX header not detected: %+v", det)
	}
	collapsed := ApplyLicense(hashContent, det, LicenseCollapse)
	if !strings.HasPrefix(collapsed, "#!/usr/bin/env python3\n# SPDX-License-Identifier: MIT\n") {
		t.Fatalf("collapse did not preserve shebang and add notice: %q", collapsed)
	}
	if strings.Contains(collapsed, "Copyright Example") {
		t.Error("collapse kept the old header text")
	}

	cContent := "// Copyright\n// Licensed under the Apache License, Version 2.0\n\nint x;\n"
	det = DetectLicense(cContent)
	collapsed = ApplyLicense(cContent, det, LicenseCollapse)
	if !strings.HasPrefix(collapsed, "// SPDX-License-Identifier: Apache-2.0\n") {
		t.Fatalf("C collapse = %q", collapsed)
	}
}

func TestDetectGPLVersions(t *testing.T) {
	cases := []struct {
		text string
		spdx string
	}{
		{"/* GNU General Public License\n * Version 2, June 1991\n */\n", "GPL-2.0-only"},
		{"/* GNU General Public License, version 3 or later */\n", "GPL-3.0-or-later"},
		{"# GNU Lesser General Public License version 2.1\n", "LGPL-2.1-only"},
		{"// GNU Affero General Public License v3.0\n", "AGPL-3.0-only"},
	}
	for _, tc := range cases {
		det := DetectLicense(tc.text)
		if !det.Detected {
			t.Fatalf("license not detected in %q", tc.text)
		}
		if det.SPDX != tc.spdx {
			t.Errorf("SPDX for %q = %q, want %q", tc.text, det.SPDX, tc.spdx)
		}
	}
}

func TestDetectBSDAndISC(t *testing.T) {
	bsd := `/*
 * Copyright (c) 2024
 *
 * Redistribution and use in source and binary forms, with or without
 * modification, are permitted provided that the following conditions are met:
 * 3. Neither the name of the copyright holder nor the names of its contributors
 * may be used to endorse or promote products derived from this software.
 */
int x;
`
	det := DetectLicense(bsd)
	if !det.Detected || det.SPDX != "BSD-3-Clause" {
		t.Fatalf("BSD-3 not detected: %+v", det)
	}

	isc := "// ISC License\n// Permission to use, copy, modify, and/or distribute this software for any purpose\n"
	det = DetectLicense(isc)
	if !det.Detected || det.SPDX != "ISC" {
		t.Fatalf("ISC not detected: %+v", det)
	}
}

func TestDetectSPDXWins(t *testing.T) {
	content := "// SPDX-License-Identifier: BSD-3-Clause\n// Copyright Example\n"
	det := DetectLicense(content)
	if !det.Detected {
		t.Fatal("SPDX header not detected")
	}
	if det.SPDX != "BSD-3-Clause" || det.Name != "BSD 3-Clause License" {
		t.Fatalf("SPDX detection = %+v", det)
	}
}

func TestNoLicense(t *testing.T) {
	for _, content := range []string{
		"package main\n\nfunc main() {}\n",
		"// This file implements the parser.\n// It mentions no license.\n\npackage main\n",
		"#include <stdio.h>\n",
		"",
	} {
		if det := DetectLicense(content); det.Detected {
			t.Errorf("false positive for %q: %+v", content, det)
		}
	}
}

func TestLicenseMentionOutsideHeaderIgnored(t *testing.T) {
	content := "package main\n\n// This code is distributed under the MIT License by accident.\nfunc main() {}\n"
	if det := DetectLicense(content); det.Detected {
		t.Errorf("detected a license outside the header: %+v", det)
	}
}

func TestDetectIgnoresPreprocessorHeader(t *testing.T) {
	content := "#include <stdio.h>\n#define MIT 1\nint main(void) { return 0; }\n"
	if det := DetectLicense(content); det.Detected {
		t.Errorf("preprocessor directives were treated as a header: %+v", det)
	}
}

func TestKeepIsUnchanged(t *testing.T) {
	content := "// MIT License\n// Permission is hereby granted, free of charge\n\npackage main\n"
	det := DetectLicense(content)
	if got := ApplyLicense(content, det, LicenseKeep); got != content {
		t.Error("keep mode modified the file")
	}
}
