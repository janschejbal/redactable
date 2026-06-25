package main

import _ "embed"

//go:embed templates/usageTemplate.txt
var usageTemplateString string

//go:embed templates/report.html
var reportHTML string

//go:embed templates/redacted-file-readme.txt
var readmeText string
