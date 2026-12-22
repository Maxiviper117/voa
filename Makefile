HOST := $(shell go env GOHOSTOS)
DEMOS := $(sort $(notdir $(patsubst %/main.go,%,$(wildcard cmd/*/main.go))))
DEMO ?= kitchen
RUN_TARGETS := $(addprefix run-,$(DEMOS))
BUILD_TARGETS := $(addprefix build-,$(DEMOS))
BIN := dist/$(HOST)/bin

ifeq ($(HOST),windows)
EXE := .exe
MSYS2 ?= C:/msys64
# Let Windows PowerShell locate its own modules when Make runs under pwsh.
unexport PSModulePath
else ifneq ($(HOST),linux)
$(error Expected Windows or Linux and Go on PATH, got GOHOSTOS="$(HOST)")
endif

.DEFAULT_GOAL := help
.PHONY: help build run $(BUILD_TARGETS) $(RUN_TARGETS)

help:
	@echo Host: $(HOST)
	@echo Demos: $(DEMOS)
	@echo make build             - build all demos
	@echo make build-kitchen     - build one demo
	@echo make run               - run $(DEMO)
	@echo make run-behaviorlab   - build and launch a demo
	@echo make run-typebench ARGS=-projects

build: $(BUILD_TARGETS)
run: run-$(DEMO)

ifeq ($(HOST),windows)
# Package the shared DLLs once, even when several demos are requested with -j.
.PHONY: windows-build
$(BUILD_TARGETS): windows-build
requested := $(filter $(BUILD_TARGETS) $(RUN_TARGETS),$(MAKECMDGOALS))
selected := $(sort $(patsubst build-%,%,$(patsubst run-%,%,$(requested))) $(if $(filter run,$(MAKECMDGOALS)),$(DEMO)))
windows-build:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File windows/build.ps1 -MSYS2 "$(MSYS2)" -Demos "$(if $(filter build,$(MAKECMDGOALS)),$(DEMOS),$(selected))"
else
$(BUILD_TARGETS): build-%:
	GOOS=linux CGO_ENABLED=1 go build -trimpath -o $(BIN)/$* ./cmd/$*
endif

$(RUN_TARGETS): run-%: build-%
	$(BIN)/$*$(EXE) $(ARGS)
