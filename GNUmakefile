# variables that can be changed by users
#
VERSION ?= $(shell git describe --always --abbrev=12 --dirty 2>/dev/null || echo unknown)
DATE_FMT = +%Y-%m-%d
ifdef SOURCE_DATE_EPOCH
DATE ?= $(shell date -u -d "@$(SOURCE_DATE_EPOCH)" "$(DATE_FMT)" 2>/dev/null || \
		date -u -r "$(SOURCE_DATE_EPOCH)" "$(DATE_FMT)" 2>/dev/null || \
		date -u "$(DATE_FMT)")
else
DATE ?= $(shell date "$(DATE_FMT)")
endif
is_root := $(filter 0,$(shell id -u))
# root installs system-wide, any other user under their home; PREFIX=... overrides both.
# A DESTDIR (staging for a package) is never a user install.
ifeq ($(origin PREFIX),undefined)
PREFIX := $(if $(or $(is_root),$(DESTDIR),$(if $(HOME),,nohome)),/usr/local,$(HOME)/.local)
endif
BINDIR ?= $(PREFIX)/bin
SHAREDIR ?= $(PREFIX)/share/skua
LIBDIR ?= $(PREFIX)/lib/skua
HUGO ?= hugo
GO ?= go
INSTALL ?= install
CP ?= cp
BUILD_OPTS ?= -trimpath
GO_LDFLAGS :=
GO_LDFLAGS += -X main.Version=$(VERSION)
GO_LDFLAGS += -X main.Date=$(DATE)
GO_LDFLAGS += -X github.com/seamanticus/skua/config.shareDir=$(SHAREDIR)
GO_LDFLAGS += -X github.com/seamanticus/skua/config.libDir=$(LIBDIR)
GO_LDFLAGS += $(GO_EXTRA_LDFLAGS)
CC ?= cc
CFLAGS ?= -O2 -g

# Every build output goes to $(BUILD): the binary, the filters, the site.
BUILD ?= build

# internal variables used for automatic rules generation with macros
# $1 as one shell word, whatever quotes it holds.
q = '$(subst ','\'',$1)'
# One status line per file: $1 is the mark, $2 the path, shown relative to the prefix.
status = printf ' [ %s ] %s\n' $(call q,$1) $(call q,$(patsubst $(DESTDIR)$(PREFIX)/%,%,$2))
heading = printf '\n --> %s\n\n' $(call q,$1)
# The data paths stamped into $(BUILD)/skua, kept beside it to compare at install.
stamped_paths = $(SHAREDIR) $(LIBDIR)
# What to repeat after "make <target>" to reach this install again: as root, or with
# DESTDIR or PREFIX given, the default prefix of another user would differ.
install_args = $(if $(DESTDIR), DESTDIR=$(DESTDIR))$(if $(or $(is_root),$(filter command line,$(origin PREFIX))), PREFIX=$(PREFIX))
gosrc = $(shell find * -path $(BUILD) -prune -o -type f -name '*.go' -print) go.mod go.sum
# Compiled into the binary by embed.go.
embedded = $(wildcard themes/* templates/*)
# The documentation pages, installed for :help (docs/<section>/<page>.md).
docs = $(wildcard docs/*/*.md)
cfilters = $(subst .c,,$(notdir $(wildcard filters/*.c)))
filters = $(filter-out filters/vectors filters/test.sh filters/%.c,$(wildcard filters/*))
golangci_lint = $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

# Dependencies are added dynamically to the "all" rule with macros
# The default release: skua and the C filters, in $(BUILD).
.PHONY: all
all: $(BUILD)/skua
	@:

$(BUILD)/skua: $(gosrc) $(embedded) | $(BUILD)
	$(GO) build $(BUILD_OPTS) $(GOFLAGS) -ldflags "$(GO_LDFLAGS)" -o $@ ./cmd/skua
	@printf '%s\n' $(call q,$(stamped_paths)) > $@.paths

.PHONY: dev
dev:
	$(RM) $(BUILD)/skua
	$(MAKE) --no-print-directory $(BUILD)/skua BUILD_OPTS="-trimpath -race"
	GORACE="log_path=race.log strip_path_prefix=github.com/seamanticus/skua/" GOTRACEBACK=crash $(BUILD)/skua

.PHONY: fmt
fmt:
	$(golangci_lint) fmt

.PHONY: lint
lint:
	@contrib/check-whitespace `git ls-files ':!:filters/vectors' ':!:lib/jwz/testdata' ':!:site/static/fonts' ':!:docs/images'` && \
		echo white space ok.
	@contrib/check-docs && echo docs ok.
	$(golangci_lint) run \
		$$(echo $(GOFLAGS) | sed s/-tags=/--build-tags=/)
	$(GO) run $(GOFLAGS) contrib/linters.go ./...
	@$(GO) run $(GOFLAGS) ./contrib/themegen -check && echo themes ok.

# The built-in themes are generated from contrib/themegen/palettes.json.
.PHONY: themes
themes:
	$(GO) run $(GOFLAGS) ./contrib/themegen

.PHONY: vulncheck
vulncheck:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

.PHONY: tests
tests: $(addprefix $(BUILD)/filters/,$(cfilters))
	$(GO) test $(GOFLAGS) ./...
	FILTERS_BIN=$(BUILD)/filters filters/test.sh

.PHONY: debug
debug: $(BUILD)/skua.debug
	@echo 'Run `$(BUILD)/skua.debug` and use this command in another terminal to attach a debugger:'
	@echo '    dlv attach $$(pidof skua.debug)'

$(BUILD)/skua.debug: $(gosrc) $(embedded) | $(BUILD)
	$(GO) build $(subst -trimpath,,$(GOFLAGS)) -gcflags=all="-N -l" -ldflags="$(GO_LDFLAGS)" -o $@ ./cmd/skua

# The website (GitHub Pages), from docs/ with the Hugo files in site/.
.PHONY: site
site:
	$(HUGO) --source site --destination ../$(BUILD)/site --minify --cleanDestinationDir

.PHONY: site-serve
site-serve:
	$(HUGO) server --source site

.PHONY: clean
clean:
	$(RM) -r $(BUILD)

# Dependencies are added dynamically to the "install" rule with macros
.PHONY: install
install:
	@stamped=$$(cat $(BUILD)/skua.paths 2>/dev/null); \
	if [ -n "$$stamped" ] && [ "$$stamped" != $(call q,$(stamped_paths)) ]; then \
		printf '\n [ ! ] %s\n       %s\n       %s\n' \
			"$(BUILD)/skua was built to look for its files in $$stamped," \
			$(call q,not in $(SHAREDIR) $(LIBDIR).) \
			$(call q,Rebuild with the same PREFIX: make clean && make PREFIX=$(PREFIX)); \
	fi
	@$(call heading,done; verify with: make checkinstall$(install_args))

# Prints the heading before any file is installed (an order-only prerequisite of each).
.PHONY: install-start
install-start:
	@$(call heading,installing to $(DESTDIR)$(PREFIX))

.PHONY: checkinstall
# Checks every file install would write (executables must be executable); a missing
# binary is reported in that list rather than stopping the check.
checkinstall:
	@$(call heading,checking $(DESTDIR)$(BINDIR)/skua)
	@b=$(call q,$(DESTDIR)$(BINDIR)/skua); if [ -x "$$b" ]; then "$$b" -v; else echo ' [ x ] not installed'; fi
	@$(call heading,checking files in $(DESTDIR)$(PREFIX))
	@p=$(call q,$(DESTDIR)$(PREFIX)/); x=' $(executables) '; fail=0; \
	for f in $(sort $(installed)); do \
		case "$$x" in *" $$f "*) exe=1;; *) exe=;; esac; \
		if [ ! -e "$$f" ]; then \
			printf ' [ x ] %s (missing)\n' "$${f#"$$p"}"; fail=1; \
		elif [ -n "$$exe" ] && [ ! -x "$$f" ]; then \
			printf ' [ x ] %s (not executable)\n' "$${f#"$$p"}"; fail=1; \
		else \
			printf ' [ v ] %s\n' "$${f#"$$p"}"; \
		fi; \
	done; \
	if [ $$fail = 0 ]; then \
		$(call heading,all $(words $(installed)) files installed); \
	else \
		$(call heading,incomplete: run make install$(install_args)); \
	fi; \
	exit $$fail

.PHONY: uninstall
# Removes only skua's own directories: bin/ and the shared XDG ones belong to everyone.
uninstall:
	@$(call heading,uninstalling from $(DESTDIR)$(PREFIX))
	@p=$(call q,$(DESTDIR)$(PREFIX)/); \
	echo $(installed) | tr ' ' '\n' | sort -ru | while read -r f; do \
		[ -e "$$f" ] || [ -L "$$f" ] || continue; \
		rm -f "$$f" || exit; \
		printf ' [ - ] %s\n' "$${f#"$$p"}"; \
	done
	@p=$(call q,$(DESTDIR)$(PREFIX)/); \
	echo $(filter $(DESTDIR)$(SHAREDIR)/% $(DESTDIR)$(LIBDIR)/%,$(dirs)) \
		$(DESTDIR)$(SHAREDIR)/docs $(DESTDIR)$(SHAREDIR) $(DESTDIR)$(LIBDIR) | \
	tr ' ' '\n' | sort -ru | while read -r d; do \
		if [ -d "$$d" ] && ! ls -Aq1 "$$d" | grep -q .; then \
			rmdir "$$d" || exit; \
			printf ' [ - ] %s/\n' "$${d#"$$p"}"; \
		fi; \
	done
	@$(call heading,done)

# Generate build and install rules for one filter
#
# $1: filter source path or name
#
define install_filter
ifneq ($(wildcard filters/$1.c),)
$1_src = $(BUILD)/filters/$1
$(BUILD)/filters/$1: filters/$1.c | $(BUILD)/filters
	$$(CC) $$(CFLAGS) $$(CPPFLAGS) $$(LDFLAGS) -o $$@ $$<

all: $(BUILD)/filters/$1
else
$1_src = $1
endif

$1_install_dir = $$(DESTDIR)$$(LIBDIR)/filters
dirs += $$($1_install_dir)
installed += $$($1_install_dir)/$$(notdir $1)
executables += $$($1_install_dir)/$$(notdir $1)

$$($1_install_dir)/$$(notdir $1): $$($1_src) | install-start $$($1_install_dir)
	@$$(CP) -af $$< $$@
	@$$(call status,+,$$@)

install: $$($1_install_dir)/$$(notdir $1)
endef

# Generate install rules for any file
#
# $1: source file
# $2: mode
# $3: target dir
#
define install_file
dirs += $3
installed += $3/$$(notdir $1)
$(if $(filter 755,$2),executables += $3/$$(notdir $1))

$3/$$(notdir $1): $1 | install-start $3
	@$$(INSTALL) -m$2 $$< $$@
	@$$(call status,+,$$@)

install: $3/$$(notdir $1)
endef

# Call macros to generate build and install rules
$(foreach d,$(docs),\
	$(eval $(call install_file,$d,644,$(DESTDIR)$(SHAREDIR)/$(patsubst %/,%,$(dir $d)))))
$(foreach f,$(filters) $(cfilters),\
	$(eval $(call install_filter,$f)))
$(foreach f,$(wildcard config/*.conf),\
	$(eval $(call install_file,$f,644,$(DESTDIR)$(SHAREDIR))))
$(eval $(call install_file,contrib/skua.desktop,644,$(DESTDIR)$(PREFIX)/share/applications))
$(eval $(call install_file,contrib/skua.svg,644,$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps))
$(eval $(call install_file,$(BUILD)/skua,755,$(DESTDIR)$(BINDIR)))
$(eval $(call install_file,contrib/carddav-query,755,$(DESTDIR)$(BINDIR)))

$(BUILD) $(BUILD)/filters:
	mkdir -p $@

$(sort $(dirs)):
	@mkdir -p $@

.DELETE_ON_ERROR:
