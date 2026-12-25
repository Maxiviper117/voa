HOST := $(shell go env GOHOSTOS)
DEMOS := $(sort $(notdir $(patsubst %/main.go,%,$(wildcard cmd/*/main.go))))
DEMO ?= kitchen
RUN_TARGETS := $(addprefix run-,$(DEMOS))
BUILD_TARGETS := $(addprefix build-,$(DEMOS))
BIN := dist/$(HOST)/bin
BACKEND ?= native
ifeq ($(BACKEND),native)
BIN := dist/$(HOST)-native/bin
GO_GPU := -tags=nativevulkan
ifeq ($(HOST),linux)
GO_GPU := -tags=nativewayland,nativevulkan
endif
else ifeq ($(BACKEND),x11)
ifneq ($(HOST),linux)
$(error X11 is Linux-only)
endif
BIN := dist/linux-x11/bin
GO_GPU := -tags=nativevulkan
RUN_ENV := VOA_WINDOW_HOST=x11
else ifeq ($(BACKEND),wayland-gpu)
ifneq ($(HOST),linux)
$(error Wayland is Linux-only)
endif
BIN := dist/linux-wayland-vulkan/bin
GO_GPU := -tags=nativewayland,nativevulkan
RUN_ENV := VOA_WINDOW_HOST=wayland
else ifeq ($(BACKEND),wayland)
ifneq ($(HOST),linux)
$(error Wayland is Linux-only)
endif
BIN := dist/linux-wayland/bin
GO_GPU := -tags=nativewayland
RUN_ENV := VOA_WINDOW_HOST=wayland
else ifeq ($(BACKEND),sdl3gpu)
BIN := dist/$(HOST)-sdl3gpu/bin
WINDOWS_GPU := -SDL3GPU
GO_GPU := -tags=sdl3gpu
else ifeq ($(BACKEND),blend2d)
BIN := dist/$(HOST)-blend2d/bin
WINDOWS_GPU := -SDL3GPU -Blend2DPrefix "$(BLEND2D_PREFIX)"
GO_GPU := -tags=sdl3gpu,blend2d
else ifeq ($(BACKEND),sdl2)
WINDOWS_GPU := -SDL2Legacy
GO_GPU := -tags=legacysdl
else
$(error BACKEND must be native, x11, wayland, wayland-gpu, sdl2, sdl3gpu or blend2d)
endif

ifeq ($(HOST),windows)
EXE := .exe
MSYS2 ?= C:/msys64
ifeq ($(BACKEND),blend2d)
ifeq ($(strip $(BLEND2D_PREFIX)),)
$(error Set BLEND2D_PREFIX to the Blend2D installation directory)
endif
endif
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
	@echo make run-motionlab BACKEND=sdl3gpu

build: $(BUILD_TARGETS)
run: run-$(DEMO)

ifeq ($(HOST),windows)
# Package the shared DLLs once, even when several demos are requested with -j.
.PHONY: windows-build
$(BUILD_TARGETS): windows-build
requested := $(filter $(BUILD_TARGETS) $(RUN_TARGETS),$(MAKECMDGOALS))
selected := $(sort $(patsubst build-%,%,$(patsubst run-%,%,$(requested))) $(if $(filter run,$(MAKECMDGOALS)),$(DEMO)))
windows-build:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File windows/build.ps1 $(WINDOWS_GPU) -MSYS2 "$(MSYS2)" -Demos "$(if $(filter build,$(MAKECMDGOALS)),$(DEMOS),$(selected))"
else
$(BUILD_TARGETS): build-%:
	GOOS=linux CGO_ENABLED=1 go build -trimpath $(GO_GPU) -o $(BIN)/$* ./cmd/$*
endif

$(RUN_TARGETS): run-%: build-%
	$(RUN_ENV) $(BIN)/$*$(EXE) $(ARGS)
