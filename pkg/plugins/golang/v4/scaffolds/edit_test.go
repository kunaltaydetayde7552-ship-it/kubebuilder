//go:build !integration

/*
Copyright 2026 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package scaffolds

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"sigs.k8s.io/kubebuilder/v4/pkg/plugins/golang/v4/scaffolds/internal/templates/hack"
)

var _ = Describe("Edit scaffolding of the license header", func() {
	Describe("setMakefileHeaderFile", func() {
		//nolint:lll
		const (
			manifestsWithHeader = `	"$(CONTROLLER_GEN)" rbac:roleName=manager-role crd webhook applyconfiguration:headerFile="hack/boilerplate.go.txt" paths="./..." output:crd:artifacts:config=config/crd/bases
`
			manifestsWithoutHeader = `	"$(CONTROLLER_GEN)" rbac:roleName=manager-role crd webhook applyconfiguration paths="./..." output:crd:artifacts:config=config/crd/bases
`
			generateWithHeader = `	"$(CONTROLLER_GEN)" object:headerFile="hack/boilerplate.go.txt",year=$(YEAR) paths="./..."
`
			generateWithoutHeader = `	"$(CONTROLLER_GEN)" object paths="./..."
`
			defaultYear = "YEAR ?= $(shell date +%Y)\n"
		)

		var makefilePath string

		BeforeEach(func() {
			makefilePath = filepath.Join(GinkgoT().TempDir(), "Makefile")
		})

		withNativeHeaderPath := func(content string) string {
			return strings.ReplaceAll(content, `"hack/boilerplate.go.txt"`, strconv.Quote(hack.DefaultBoilerplatePath))
		}

		// rewrite writes content to the Makefile, sets its headerFile and returns the result.
		rewrite := func(content, boilerplatePath string) string {
			GinkgoHelper()
			Expect(os.WriteFile(makefilePath, []byte(content), 0o644)).To(Succeed())
			_, err := setMakefileHeaderFile(makefilePath, boilerplatePath)
			Expect(err).NotTo(HaveOccurred())
			updated, err := os.ReadFile(makefilePath)
			Expect(err).NotTo(HaveOccurred())
			return string(updated)
		}

		It("should remove headerFile from the generate and manifests targets when there is no boilerplate", func() {
			content := "manifests: controller-gen\n" + manifestsWithHeader +
				"generate: controller-gen\n" + generateWithHeader

			Expect(rewrite(content, "")).To(Equal(
				"manifests: controller-gen\n" + manifestsWithoutHeader +
					"generate: controller-gen\n" + generateWithoutHeader))
		})

		It("should add headerFile to the generate and manifests targets when there is a boilerplate", func() {
			content := "manifests: controller-gen\n" + manifestsWithoutHeader +
				"generate: controller-gen\n" + generateWithoutHeader

			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(withNativeHeaderPath(
				defaultYear + "manifests: controller-gen\n" + manifestsWithHeader +
					"generate: controller-gen\n" + generateWithHeader)))
		})

		It("should match the generators of the scaffolded Makefile", func() {
			Expect(withNativeHeaderPath(generateWithHeader)).To(ContainSubstring(
				generatorWithHeaderFile(makefileObjectGenerator, hack.DefaultBoilerplatePath)))
			Expect(withNativeHeaderPath(manifestsWithHeader)).To(ContainSubstring(
				makefileManifestsGeneratorsWithSSA(hack.DefaultBoilerplatePath)))
			Expect(manifestsWithoutHeader).To(ContainSubstring(makefileManifestsGeneratorsWithSSA("")))
		})

		It("should not change a Makefile that already matches", func() {
			withHeader := defaultYear + "generate: controller-gen\n" + generateWithHeader + manifestsWithHeader
			withoutHeader := "generate: controller-gen\n" + generateWithoutHeader + manifestsWithoutHeader

			Expect(os.WriteFile(makefilePath, []byte(withHeader), 0o644)).To(Succeed())
			Expect(setMakefileHeaderFile(makefilePath, hack.DefaultBoilerplatePath)).To(BeFalse())
			Expect(os.WriteFile(makefilePath, []byte(withoutHeader), 0o644)).To(Succeed())
			Expect(setMakefileHeaderFile(makefilePath, "")).To(BeFalse())
		})

		It("should skip a project without a Makefile", func() {
			Expect(setMakefileHeaderFile(makefilePath, hack.DefaultBoilerplatePath)).To(BeFalse())
			_, err := os.Stat(makefilePath)
			Expect(os.IsNotExist(err)).To(BeTrue())
		})

		It("should remove headerFile written by older releases without the year", func() {
			content := `	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."
`

			Expect(rewrite(content, "")).To(Equal(`	$(CONTROLLER_GEN) object paths="./..."
`))
		})

		const legacyGenerate = `	"$(CONTROLLER_GEN)" object:headerFile="hack/boilerplate.go.txt" paths="./..."
`

		It("should migrate a legacy object header and define YEAR once", func() {
			content := "# " + generateWithHeader + "# " + defaultYear +
				"generate: controller-gen\n"
			want := defaultYear + content + generateWithHeader

			Expect(rewrite(content+legacyGenerate, hack.DefaultBoilerplatePath)).To(Equal(want))
			Expect(setMakefileHeaderFile(makefilePath, hack.DefaultBoilerplatePath)).To(BeFalse())
			Expect(os.ReadFile(makefilePath)).To(Equal([]byte(want)))
		})

		It("should preserve explicit YEAR assignments and fixed generator years during legacy migration", func() {
			const fixedYearGenerate = `	"$(CONTROLLER_GEN)" object:headerFile="hack/boilerplate.go.txt",year=2025 paths="./..."
`
			for _, definition := range []string{defaultYear, "YEAR := 2024\n", "override YEAR = 2024\n"} {
				content := definition + "generate: controller-gen\n" + fixedYearGenerate

				Expect(rewrite(content+legacyGenerate, hack.DefaultBoilerplatePath)).To(Equal(content + generateWithHeader))
			}
		})

		It("should ignore YEAR assignments inside define bodies and continued comments", func() {
			for _, definition := range []string{
				"define sample\ndefine nested\n" + defaultYear + "endef\nendef\n",
				"# This comment continues \\\n" + defaultYear,
			} {
				content := definition + "generate: controller-gen\n"

				Expect(rewrite(content+legacyGenerate, hack.DefaultBoilerplatePath)).
					To(Equal(defaultYear + content + generateWithHeader))
			}
		})

		It("should remove headerFile with a fixed year", func() {
			content := `	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt",year=2025 paths="./..."
`

			Expect(rewrite(content, "")).To(Equal(`	$(CONTROLLER_GEN) object paths="./..."
`))
		})

		It("should keep a headerFile that points to another file", func() {
			content := `	"$(CONTROLLER_GEN)" object:headerFile="hack/custom.txt" paths="./..."
`

			Expect(rewrite(content, "")).To(Equal(content))
			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(content))
		})

		It("should remove a headerFile written with single quotes", func() {
			content := `	"$(CONTROLLER_GEN)" object:headerFile='hack/boilerplate.go.txt',year=$(YEAR) paths="./..."
`

			Expect(rewrite(content, "")).To(Equal(`	"$(CONTROLLER_GEN)" object paths="./..."
`))
		})

		It("should not change the arguments of other commands on the same line", func() {
			content := `	"$(CONTROLLER_GEN)" object && cp object object.bak
`
			want := `	"$(CONTROLLER_GEN)" object:headerFile="hack/boilerplate.go.txt",year=$(YEAR) && cp object object.bak
`

			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(defaultYear + withNativeHeaderPath(want)))
			Expect(rewrite(want, "")).To(Equal(content))
		})

		It("should change a controller-gen command that follows another command", func() {
			content := `	cd api && GOFLAGS=-mod=mod bin/controller-gen object
`
			want := `	cd api && GOFLAGS=-mod=mod bin/controller-gen object:headerFile="hack/boilerplate.go.txt",year=$(YEAR)
`

			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(defaultYear + withNativeHeaderPath(want)))
			Expect(rewrite(want, "")).To(Equal(content))
		})

		It("should change every controller-gen command on the same line", func() {
			content := `	$(CONTROLLER_GEN) object paths="./api/..." && $(CONTROLLER_GEN) object paths="./internal/..."
`
			want := `	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt",year=$(YEAR) paths="./api/..." && ` +
				`$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt",year=$(YEAR) paths="./internal/..."
`

			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(defaultYear + withNativeHeaderPath(want)))
			Expect(rewrite(want, "")).To(Equal(content))
		})

		It("should keep the shell separator that follows the year", func() {
			for _, separator := range []string{";", "&&", "||", "|"} {
				content := `	$(CONTROLLER_GEN) object` + separator + ` echo done
`
				for _, year := range []string{"$(YEAR)", "2025"} {
					withHeaderFile := `	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt",year=` +
						year + separator + ` echo done
`
					Expect(rewrite(withHeaderFile, "")).To(Equal(content))
				}
				want := `	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt",year=$(YEAR)` + separator + ` echo done
`
				Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(defaultYear + withNativeHeaderPath(want)))
			}
		})

		It("should change a controller-gen command continued on the next line", func() {
			content := `	"$(CONTROLLER_GEN)" rbac:roleName=manager-role crd webhook \
		applyconfiguration paths="./..."
`
			want := `	"$(CONTROLLER_GEN)" rbac:roleName=manager-role crd webhook \
		applyconfiguration:headerFile="hack/boilerplate.go.txt" paths="./..."
`

			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(withNativeHeaderPath(want)))
			Expect(rewrite(want, "")).To(Equal(content))
		})

		It("should only change controller-gen commands", func() {
			content := `# "$(CONTROLLER_GEN)" object:headerFile="hack/boilerplate.go.txt"
	@echo object applyconfiguration
	go run ./tools object:headerFile="hack/boilerplate.go.txt"
	"$(CONTROLLER_GEN)" paths="./..." # object
	@echo \
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt"
	@echo \
	$(CONTROLLER_GEN) object
	@echo 'quoted separator \
	; $(CONTROLLER_GEN) object paths=./...'
`

			Expect(rewrite(content, "")).To(Equal(content))
			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(content))

			command := "\tcd api && \\\n" + generateWithoutHeader
			want := "\tcd api && \\\n" + generateWithHeader
			Expect(rewrite(content+command, hack.DefaultBoilerplatePath)).To(Equal(defaultYear + content +
				withNativeHeaderPath(want)))
			Expect(rewrite(content+want, "")).To(Equal(content + command))
		})

		It("should only recognize unquoted and unescaped shell separators", func() {
			content := "	@echo '; \"$(CONTROLLER_GEN)\" object:headerFile=\"hack/boilerplate.go.txt\"'\n" +
				"	@echo \"; $(CONTROLLER_GEN) object\"\n" +
				"	@echo \\; $(CONTROLLER_GEN) object\n" +
				"	@echo '# ; $(CONTROLLER_GEN) object'; $(CONTROLLER_GEN) object\n"
			want := strings.TrimSuffix(content, "object\n") +
				generatorWithHeaderFile(makefileObjectGenerator, hack.DefaultBoilerplatePath) + "\n"

			Expect(rewrite(content, "")).To(Equal(content))
			Expect(rewrite(content, hack.DefaultBoilerplatePath)).To(Equal(defaultYear + want))
			Expect(rewrite(want, "")).To(Equal(content))
		})
	})
})
