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
PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
SHAREDIR ?= $(PREFIX)/share/skua
LIBEXECDIR ?= $(PREFIX)/libexec/skua
MANDIR ?= $(PREFIX)/share/man
GO ?= go
INSTALL ?= install
CP ?= cp
BUILD_OPTS ?= -trimpath
GO_LDFLAGS :=
GO_LDFLAGS += -X main.Version=$(VERSION)
GO_LDFLAGS += -X main.Date=$(DATE)
GO_LDFLAGS += -X github.com/seamanticus/skua/config.shareDir=$(SHAREDIR)
GO_LDFLAGS += -X github.com/seamanticus/skua/config.libexecDir=$(LIBEXECDIR)
GO_LDFLAGS += $(GO_EXTRA_LDFLAGS)
CC ?= cc
CFLAGS ?= -O2 -g

# Every build output goes to $(BUILD): the binary, filters and man pages.
BUILD ?= build

# internal variables used for automatic rules generation with macros
gosrc = $(shell find * -path $(BUILD) -prune -o -type f -name '*.go' -print) go.mod go.sum
man1 = $(subst .scd,,$(notdir $(wildcard docs/*.1.scd)))
man5 = $(subst .scd,,$(notdir $(wildcard docs/*.5.scd)))
man7 = $(subst .scd,,$(notdir $(wildcard docs/*.7.scd)))
docs = $(man1) $(man5) $(man7)
cfilters = $(subst .c,,$(notdir $(wildcard filters/*.c)))
filters = $(filter-out filters/vectors filters/test.sh filters/%.c,$(wildcard filters/*))
golangci_lint = $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

# Dependencies are added dynamically to the "all" rule with macros
# The default release: skua, the C filters and the man pages, in $(BUILD).
.PHONY: all
all: $(BUILD)/skua
	@:

$(BUILD)/skua: $(gosrc) | $(BUILD)
	$(GO) build $(BUILD_OPTS) $(GOFLAGS) -ldflags "$(GO_LDFLAGS)" -o $@ ./cmd/skua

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
	@contrib/check-whitespace `git ls-files ':!:filters/vectors' ':!:lib/jwz/testdata'` && \
		echo white space ok.
	@contrib/check-docs && echo docs ok.
	$(golangci_lint) run \
		$$(echo $(GOFLAGS) | sed s/-tags=/--build-tags=/)
	$(GO) run $(GOFLAGS) contrib/linters.go ./...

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

$(BUILD)/skua.debug: $(gosrc) | $(BUILD)
	$(GO) build $(subst -trimpath,,$(GOFLAGS)) -gcflags=all="-N -l" -ldflags="$(GO_LDFLAGS)" -o $@ ./cmd/skua

.PHONY: doc
doc: $(addprefix $(BUILD)/man/,$(docs))
	@:

.PHONY: clean
clean:
	$(RM) -r $(BUILD)

# Dependencies are added dynamically to the "install" rule with macros
.PHONY: install
install:
	@:

.PHONY: checkinstall
checkinstall:
	$(DESTDIR)$(BINDIR)/skua -v
	for m in $(man1); do test -e $(DESTDIR)$(MANDIR)/man1/$$m || exit; done
	for m in $(man5); do test -e $(DESTDIR)$(MANDIR)/man5/$$m || exit; done
	for m in $(man7); do test -e $(DESTDIR)$(MANDIR)/man7/$$m || exit; done

.PHONY: uninstall
uninstall:
	@echo $(installed) | tr ' ' '\n' | sort -ru | while read -r f; do \
		echo rm -f $$f && rm -f $$f || exit; \
	done
	@echo $(dirs) | tr ' ' '\n' | sort -ru | while read -r d; do \
		if [ -d $$d ] && ! ls -Aq1 $$d | grep -q .; then \
			echo rmdir $$d && rmdir $$d || exit; \
		fi; \
	done

# Generate build and install rules for one man page
#
# $1: man page name (e.g: aerc.1)
#
define install_man
$(BUILD)/man/$1: docs/$1.scd | $(BUILD)/man
	scdoc < $$< > $$@

$1_section = $$(subst .,,$$(suffix $1))
$1_install_dir = $$(DESTDIR)$$(MANDIR)/man$$($1_section)
dirs += $$($1_install_dir)
installed += $$($1_install_dir)/$1

$$($1_install_dir)/$1: $(BUILD)/man/$1 | $$($1_install_dir)
	$$(INSTALL) -m644 $$< $$@

all: $(BUILD)/man/$1
install: $$($1_install_dir)/$1
endef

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

$1_install_dir = $$(DESTDIR)$$(LIBEXECDIR)/filters
dirs += $$($1_install_dir)
installed += $$($1_install_dir)/$$(notdir $1)

$$($1_install_dir)/$$(notdir $1): $$($1_src) | $$($1_install_dir)
	$$(CP) -af $$< $$@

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

$3/$$(notdir $1): $1 | $3
	$$(INSTALL) -m$2 $$< $$@

install: $3/$$(notdir $1)
endef

# Call macros to generate build and install rules
$(foreach m,$(docs),\
	$(eval $(call install_man,$m)))
$(foreach f,$(filters) $(cfilters),\
	$(eval $(call install_filter,$f)))
$(foreach f,$(wildcard config/*.conf),\
	$(eval $(call install_file,$f,644,$(DESTDIR)$(SHAREDIR))))
$(foreach s,$(wildcard stylesets/*),\
	$(eval $(call install_file,$s,644,$(DESTDIR)$(SHAREDIR)/stylesets)))
$(foreach t,$(wildcard templates/*),\
	$(eval $(call install_file,$t,644,$(DESTDIR)$(SHAREDIR)/templates)))
$(eval $(call install_file,contrib/skua.desktop,644,$(DESTDIR)$(PREFIX)/share/applications))
$(eval $(call install_file,contrib/skua.svg,644,$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps))
$(eval $(call install_file,$(BUILD)/skua,755,$(DESTDIR)$(BINDIR)))
$(eval $(call install_file,contrib/carddav-query,755,$(DESTDIR)$(BINDIR)))

$(BUILD) $(BUILD)/filters $(BUILD)/man:
	mkdir -p $@

$(sort $(dirs)):
	mkdir -p $@

.DELETE_ON_ERROR:
