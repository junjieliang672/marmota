#!/bin/bash

# =============================================================================
# macOS Hotkey Setup Script
# =============================================================================
# This script configures macOS-style hotkeys for WezTerm, Neovide/Neovim,
# and Marmota. It can be run on any Mac to apply consistent hotkey settings.
#
# Usage: ./setup-macos-hotkeys.sh [OPTIONS]
# See --help for available options
# =============================================================================

# Color definitions
green='\033[0;32m'
red='\033[0;31m'
yellow='\033[0;33m'
cyan='\033[0;36m'
bright_green='\033[1;32m'
bright_yellow='\033[1;33m'
bright_cyan='\033[1;36m'
bright_red='\033[1;31m'
nc='\033[0m' # No Color

# Script flags
DRY_RUN=false
CONFIGURE_WEZTERM=true
CONFIGURE_NEOVIM=true
CONFIGURE_MARMOTA=true
PATCH_CMD_K=false
WEZTERM_LOOK=false
MARMOTA_KEYS=false
CONFIGURE_MICRO=true
NO_COLOR=false

# =============================================================================
# Helper Functions
# =============================================================================

print_banner() {
    if [[ $NO_COLOR == false ]]; then
        echo -e "${bright_cyan}"
        cat << 'EOF'
+----------------------------------------------------------+
|                                                          |
|   macOS Hotkey Setup Script                              |
|                                                          |
+----------------------------------------------------------+
EOF
        echo -e "${nc}"
    else
        echo "macOS Hotkey Setup Script"
        echo "========================="
    fi
}

print_help() {
    cat << 'EOF'
Usage: ./setup-macos-hotkeys.sh [OPTIONS]

Options:
  --dry-run         Show what would be done without making changes
  --wezterm         Configure WezTerm only
  --neovim          Configure Neovim only
  --marmota       Configure Marmota only
  --cmd-k           Only make Cmd+K leave Marmota alone, in your existing
                    ~/.wezterm.lua (everything else in it stays)
  --wezterm-look    Only add or update Marmota's block in ~/.wezterm.lua: the
                    active pane bright, blue lines between panes (./build.sh
                    runs this)
  --micro           Only make micro Marmota's editor: installs micro and the
                    tools its searches use, Marmota's settings, keys and plugin
                    for it in ~/.config/micro (yours are backed up), the keys
                    block in ~/.wezterm.lua, and sets editor = "micro" in
                    Marmota's config and $EDITOR to micro in ~/.zshenv, for
                    Claude Code's ctrl+G; and Marmota's keys, as --keys
                    (./build.sh runs this)
  --keys            Only bring Marmota's own keys up to date in
                    ~/.config/marmota/hotkeys.toml: a key that still has an
                    old default gets today's (s: the session that needs you,
                    z: go to), a missing key is added, a key you chose stays;
                    the file as it was is kept beside it
  --all             Configure everything (default)
  --no-color        Disable colored output
  -h, --help        Show this help message

Description:
  This script sets up macOS-style hotkeys for:
  - WezTerm: Cmd+Arrow navigation, Opt+Arrow word movement, etc.
  - Neovim: gy to yank an @file#L12-15 reference (what Claude Code attaches) instead of the text; gY absolute
  - Marmota: its keys, brought up to date in ~/.config/marmota/hotkeys.toml,
    and micro as its editor

  Existing configs are backed up with timestamps before being overwritten.

Examples:
  ./setup-macos-hotkeys.sh              # Configure everything
  ./setup-macos-hotkeys.sh --dry-run    # Preview changes
  ./setup-macos-hotkeys.sh --wezterm    # Only configure WezTerm
  ./setup-macos-hotkeys.sh --neovim     # Only configure Neovim
  ./setup-macos-hotkeys.sh --cmd-k      # Only change Cmd+K in ~/.wezterm.lua

EOF
}

log_info() {
    if [[ $NO_COLOR == false ]]; then
        echo -e "${bright_cyan}>${nc} $1"
    else
        echo "> $1"
    fi
}

log_success() {
    if [[ $NO_COLOR == false ]]; then
        echo -e "${bright_green}+${nc} $1"
    else
        echo "+ $1"
    fi
}

log_warning() {
    if [[ $NO_COLOR == false ]]; then
        echo -e "${bright_yellow}!${nc} $1"
    else
        echo "! $1"
    fi
}

log_error() {
    if [[ $NO_COLOR == false ]]; then
        echo -e "${bright_red}x${nc} $1"
    else
        echo "x $1"
    fi
}

# =============================================================================
# Argument Parsing
# =============================================================================

parse_args() {
    # Check if specific components are requested
    local specific_requested=false

    while [[ $# -gt 0 ]]; do
        case $1 in
            --dry-run)
                DRY_RUN=true
                shift
                ;;
            --wezterm)
                if [[ $specific_requested == false ]]; then
                    CONFIGURE_WEZTERM=false
                    CONFIGURE_NEOVIM=false
                    CONFIGURE_MARMOTA=false
                    CONFIGURE_MICRO=false
                    specific_requested=true
                fi
                CONFIGURE_WEZTERM=true
                shift
                ;;
            --neovim)
                if [[ $specific_requested == false ]]; then
                    CONFIGURE_WEZTERM=false
                    CONFIGURE_NEOVIM=false
                    CONFIGURE_MARMOTA=false
                    CONFIGURE_MICRO=false
                    specific_requested=true
                fi
                CONFIGURE_NEOVIM=true
                shift
                ;;
            --marmota)
                if [[ $specific_requested == false ]]; then
                    CONFIGURE_WEZTERM=false
                    CONFIGURE_NEOVIM=false
                    CONFIGURE_MARMOTA=false
                    CONFIGURE_MICRO=false
                    specific_requested=true
                fi
                CONFIGURE_MARMOTA=true
                shift
                ;;
            --cmd-k)
                if [[ $specific_requested == false ]]; then
                    CONFIGURE_WEZTERM=false
                    CONFIGURE_NEOVIM=false
                    CONFIGURE_MARMOTA=false
                    CONFIGURE_MICRO=false
                    specific_requested=true
                fi
                PATCH_CMD_K=true
                shift
                ;;
            --micro)
                if [[ $specific_requested == false ]]; then
                    CONFIGURE_WEZTERM=false
                    CONFIGURE_NEOVIM=false
                    CONFIGURE_MARMOTA=false
                    CONFIGURE_MICRO=false
                    specific_requested=true
                fi
                CONFIGURE_MICRO=true
                WEZTERM_LOOK=true
                shift
                ;;
            --wezterm-look)
                if [[ $specific_requested == false ]]; then
                    CONFIGURE_WEZTERM=false
                    CONFIGURE_NEOVIM=false
                    CONFIGURE_MARMOTA=false
                    CONFIGURE_MICRO=false
                    specific_requested=true
                fi
                WEZTERM_LOOK=true
                shift
                ;;
            --keys)
                if [[ $specific_requested == false ]]; then
                    CONFIGURE_WEZTERM=false
                    CONFIGURE_NEOVIM=false
                    CONFIGURE_MARMOTA=false
                    CONFIGURE_MICRO=false
                    specific_requested=true
                fi
                MARMOTA_KEYS=true
                shift
                ;;
            --all)
                CONFIGURE_WEZTERM=true
                CONFIGURE_NEOVIM=true
                CONFIGURE_MARMOTA=true
                CONFIGURE_MICRO=true
                shift
                ;;
            --no-color)
                NO_COLOR=true
                shift
                ;;
            -h|--help)
                print_help
                exit 0
                ;;
            *)
                log_error "Unknown option: $1"
                echo "Use --help for usage information"
                exit 1
                ;;
        esac
    done
}

# =============================================================================
# Backup Function
# =============================================================================

backup_file() {
    local file="$1"
    if [[ -f "$file" ]]; then
        local timestamp=$(date +%Y%m%d-%H%M%S)
        local backup="${file}.backup.${timestamp}"
        if [[ $DRY_RUN == true ]]; then
            log_info "[DRY RUN] Would backup: $file -> $backup"
        else
            cp "$file" "$backup"
            log_success "Backed up: $file -> $backup"
        fi
    fi
}

# =============================================================================
# WezTerm Configuration
# =============================================================================

# wezterm_cmd_k_block prints Cmd+K's entry in config.keys. Cmd+K clears the
# scrollback and the screen without telling the program in the pane, and
# Marmota, which redraws only what changes, then stayed blank: in Marmota
# it does nothing.
wezterm_cmd_k_block() {
    cat << 'CMD_K_EOF'
  -- Clear scrollback, but not in Marmota: it can't tell the screen was
  -- cleared, and would stay blank until something redrew it
  {
    key = 'k',
    mods = 'CMD',
    action = wezterm.action_callback(function(window, pane)
      local program = (pane:get_foreground_process_name() or ''):match('[^/\\]+$')
      if program == 'y' then
        return
      end
      window:perform_action(wezterm.action.ClearScrollback 'ScrollbackAndViewport', pane)
    end),
  },
CMD_K_EOF
}

# patch_wezterm_cmd_k puts that entry in place of Cmd+K's in an existing
# ~/.wezterm.lua, and leaves the rest of it as it is.
patch_wezterm_cmd_k() {
    if [[ $PATCH_CMD_K == false ]]; then
        return
    fi

    echo ""
    log_info "Making Cmd+K leave Marmota alone..."

    local wezterm_config="$HOME/.wezterm.lua"
    if [[ ! -f "$wezterm_config" ]]; then
        log_warning "There is no $wezterm_config: --wezterm writes one with it"
        return
    fi
    if grep -q "program == 'y'" "$wezterm_config"; then
        log_success "Cmd+K already leaves Marmota alone"
        return
    fi
    if ! grep -q "ClearScrollback 'ScrollbackAndViewport'" "$wezterm_config"; then
        log_warning "Cmd+K has no entry in $wezterm_config to change; add this to config.keys:"
        wezterm_cmd_k_block
        return
    fi
    if [[ $DRY_RUN == true ]]; then
        log_info "[DRY RUN] Would change Cmd+K's entry in $wezterm_config"
        return
    fi

    backup_file "$wezterm_config"
    MARMOTA_CMD_K="$(wezterm_cmd_k_block)" perl -0777 -pi -e \
        's/(?:[ \t]*-- Clear scrollback[^\n]*\n)?[ \t]*\{\s*key = .k.,\s*mods = .CMD.,\s*action = wezterm\.action\.ClearScrollback .ScrollbackAndViewport.,\s*\},[ \t]*\n/$ENV{MARMOTA_CMD_K}\n/' \
        "$wezterm_config"
    if grep -q "program == 'y'" "$wezterm_config"; then
        log_success "Cmd+K leaves Marmota alone now; WezTerm reloads its config by itself"
    else
        log_error "Couldn't change Cmd+K's entry in $wezterm_config; put this in its place:"
        wezterm_cmd_k_block
    fi
}

configure_wezterm() {
    if [[ $CONFIGURE_WEZTERM == false ]]; then
        return
    fi

    echo ""
    log_info "Configuring WezTerm..."

    local wezterm_config="$HOME/.wezterm.lua"

    # Backup existing config
    backup_file "$wezterm_config"

    if [[ $DRY_RUN == true ]]; then
        log_info "[DRY RUN] Would create: $wezterm_config"
        return
    fi

    {
        cat << 'WEZTERM_EOF'
local wezterm = require 'wezterm'
local config = {}

-- Use config builder if available (WezTerm 20220807 and later)
if wezterm.config_builder then
  config = wezterm.config_builder()
end

-- ============================================
-- Appearance
-- ============================================

-- Color scheme
config.color_scheme = 'Tokyo Night'

-- Font configuration
config.font = wezterm.font('JetBrains Mono', { weight = 'Regular' })
config.font_size = 14.0

-- Window appearance
config.window_decorations = 'RESIZE'
config.window_background_opacity = 0.95
config.macos_window_background_blur = 20

-- Tab bar
config.enable_tab_bar = true
config.hide_tab_bar_if_only_one_tab = true
config.use_fancy_tab_bar = false
config.tab_bar_at_bottom = false

-- ============================================
-- Key Bindings
-- ============================================

config.keys = {
  -- Tab management
  {
    key = 't',
    mods = 'CMD',
    action = wezterm.action.SpawnTab 'CurrentPaneDomain',
  },
  {
    key = 'w',
    mods = 'CMD',
    action = wezterm.action.CloseCurrentTab { confirm = true },
  },
  {
    key = '[',
    mods = 'CMD',
    action = wezterm.action.ActivateTabRelative(-1),
  },
  {
    key = ']',
    mods = 'CMD',
    action = wezterm.action.ActivateTabRelative(1),
  },

  -- Pane splitting
  {
    key = 'd',
    mods = 'CMD',
    action = wezterm.action.SplitHorizontal { domain = 'CurrentPaneDomain' },
  },
  {
    key = 'd',
    mods = 'CMD|SHIFT',
    action = wezterm.action.SplitVertical { domain = 'CurrentPaneDomain' },
  },

  -- Pane navigation
  {
    key = 'LeftArrow',
    mods = 'CMD|OPT',
    action = wezterm.action.ActivatePaneDirection 'Left',
  },
  {
    key = 'RightArrow',
    mods = 'CMD|OPT',
    action = wezterm.action.ActivatePaneDirection 'Right',
  },
  {
    key = 'UpArrow',
    mods = 'CMD|OPT',
    action = wezterm.action.ActivatePaneDirection 'Up',
  },
  {
    key = 'DownArrow',
    mods = 'CMD|OPT',
    action = wezterm.action.ActivatePaneDirection 'Down',
  },

  -- Pane resizing
  {
    key = 'LeftArrow',
    mods = 'CMD|SHIFT',
    action = wezterm.action.AdjustPaneSize { 'Left', 5 },
  },
  {
    key = 'RightArrow',
    mods = 'CMD|SHIFT',
    action = wezterm.action.AdjustPaneSize { 'Right', 5 },
  },
  {
    key = 'UpArrow',
    mods = 'CMD|SHIFT',
    action = wezterm.action.AdjustPaneSize { 'Up', 5 },
  },
  {
    key = 'DownArrow',
    mods = 'CMD|SHIFT',
    action = wezterm.action.AdjustPaneSize { 'Down', 5 },
  },

  -- Close current pane
  {
    key = 'w',
    mods = 'CMD|SHIFT',
    action = wezterm.action.CloseCurrentPane { confirm = true },
  },

WEZTERM_EOF
        wezterm_cmd_k_block
        cat << 'WEZTERM_EOF'

  -- Toggle fullscreen
  {
    key = 'Enter',
    mods = 'CMD|SHIFT',
    action = wezterm.action.ToggleFullScreen,
  },

  -- Copy/Paste
  {
    key = 'c',
    mods = 'CMD',
    action = wezterm.action.CopyTo 'Clipboard',
  },
  {
    key = 'v',
    mods = 'CMD',
    action = wezterm.action.PasteFrom 'Clipboard',
  },

  -- Search
  {
    key = 'f',
    mods = 'CMD',
    action = wezterm.action.Search 'CurrentSelectionOrEmptyString',
  },

  -- Activate command palette
  {
    key = 'p',
    mods = 'CMD|SHIFT',
    action = wezterm.action.ActivateCommandPalette,
  },

  -- Quick select URLs/paths
  {
    key = 'u',
    mods = 'CMD|SHIFT',
    action = wezterm.action.QuickSelectArgs {
      patterns = {
        'https?://\\S+',
        'file://\\S+',
        '\\S+\\.\\S+',
      },
    },
  },

  -- Switch to specific tabs (1-9)
  {
    key = '1',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(0),
  },
  {
    key = '2',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(1),
  },
  {
    key = '3',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(2),
  },
  {
    key = '4',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(3),
  },
  {
    key = '5',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(4),
  },
  {
    key = '6',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(5),
  },
  {
    key = '7',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(6),
  },
  {
    key = '8',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(7),
  },
  {
    key = '9',
    mods = 'CMD',
    action = wezterm.action.ActivateTab(8),
  },

  -- Option + Arrow: Word movement (macOS style)
  {
    key = 'LeftArrow',
    mods = 'OPT',
    action = wezterm.action.SendString '\x1bb', -- backward-word
  },
  {
    key = 'RightArrow',
    mods = 'OPT',
    action = wezterm.action.SendString '\x1bf', -- forward-word
  },

  -- Command + Arrow: Line start/end (macOS style)
  {
    key = 'LeftArrow',
    mods = 'CMD',
    action = wezterm.action.SendString '\x01', -- Ctrl-A, beginning-of-line
  },
  {
    key = 'RightArrow',
    mods = 'CMD',
    action = wezterm.action.SendString '\x05', -- Ctrl-E, end-of-line
  },

  -- Option + Backspace: Delete previous word
  {
    key = 'Backspace',
    mods = 'OPT',
    action = wezterm.action.SendString '\x17', -- Ctrl-W
  },

  -- Command + Backspace: Delete to line start
  {
    key = 'Backspace',
    mods = 'CMD',
    action = wezterm.action.SendString '\x15', -- Ctrl-U
  },

  {
    key = 'Enter',
    mods = 'SHIFT',
    action = wezterm.action.SendString '\n',
  },
}

-- ============================================
-- Mouse Bindings
-- ============================================

config.mouse_bindings = {
  -- Open links with CMD+click
  {
    event = { Up = { streak = 1, button = 'Left' } },
    mods = 'CMD',
    action = wezterm.action.OpenLinkAtMouseCursor,
  },
}

-- ============================================
-- Performance
-- ============================================

config.max_fps = 120
config.animation_fps = 60
config.cursor_blink_rate = 800

-- ============================================
-- Other Settings
-- ============================================

-- Scrollback
config.scrollback_lines = 10000

return config
WEZTERM_EOF
    } > "$wezterm_config"

    if [[ $? -eq 0 ]]; then
        log_success "WezTerm configuration created at $wezterm_config"
    else
        log_error "Failed to create WezTerm configuration"
    fi
}

# =============================================================================
# Neovim Configuration
# =============================================================================
# macOS Command-key hotkeys are not configured: Neovide has been removed and
# terminal neovim cannot capture Command combinations anyway. What we do install
# is the marmota_yank_ref module, so files opened from Marmota with `e` can yank an
# @file#L12-15 reference, which Claude Code attaches when pasted, instead of the
# selected text.
# =============================================================================

configure_neovim() {
    if [[ $CONFIGURE_NEOVIM == false ]]; then
        return
    fi

    echo ""
    log_info "Configuring Neovim..."

    local script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    local source_module="$script_dir/scripts/nvim/marmota_yank_ref.lua"
    local nvim_lua_dir="$HOME/.config/nvim/lua"
    local target_module="$nvim_lua_dir/marmota_yank_ref.lua"

    if [[ ! -f "$source_module" ]]; then
        log_error "Missing $source_module - skipping marmota_yank_ref install"
        return
    fi

    if [[ ! -d "$nvim_lua_dir" ]]; then
        log_warning "No $nvim_lua_dir found - skipping marmota_yank_ref install"
        log_info "Install a neovim config (e.g. NvChad) and re-run with --neovim"
        return
    fi

    # The module's name from before the program was Marmota (the one line
    # here that says it): that file goes, and the line that loads it loads
    # this one.
    local old_module="spf_yank_ref" old_loader
    if [[ -f "$nvim_lua_dir/$old_module.lua" ]]; then
        if [[ $DRY_RUN == true ]]; then
            log_info "[DRY RUN] Would remove $nvim_lua_dir/$old_module.lua, for marmota_yank_ref.lua"
        else
            rm -f "$nvim_lua_dir/$old_module.lua"
            log_success "Removed $nvim_lua_dir/$old_module.lua (it is marmota_yank_ref.lua now)"
        fi
    fi
    for old_loader in "$nvim_lua_dir/mappings.lua" "$HOME/.config/nvim/init.lua"; do
        if [[ -f "$old_loader" ]] && grep -q "$old_module" "$old_loader"; then
            if [[ $DRY_RUN == true ]]; then
                log_info "[DRY RUN] Would load marmota_yank_ref in $old_loader"
            else
                backup_file "$old_loader"
                sed -i.tmp -e "s/$old_module/marmota_yank_ref/g" "$old_loader"
                rm -f "$old_loader.tmp"
                log_success "$old_loader loads marmota_yank_ref"
            fi
        fi
    done

    # Install the module itself
    if cmp -s "$source_module" "$target_module"; then
        log_success "marmota_yank_ref.lua already up to date"
    else
        backup_file "$target_module"
        if [[ $DRY_RUN == true ]]; then
            log_info "[DRY RUN] Would copy: $source_module -> $target_module"
        else
            cp "$source_module" "$target_module"
            log_success "Installed $target_module"
        fi
    fi

    # Make sure something requires it. NvChad keeps user mappings in
    # lua/mappings.lua; otherwise fall back to init.lua.
    local require_line='require "marmota_yank_ref"'
    local loader="$nvim_lua_dir/mappings.lua"
    if [[ ! -f "$loader" ]]; then
        loader="$HOME/.config/nvim/init.lua"
    fi

    if [[ ! -f "$loader" ]]; then
        log_warning "No mappings.lua or init.lua found - add this line yourself:"
        echo "      $require_line"
    elif grep -q "marmota_yank_ref" "$loader"; then
        log_success "$loader already loads marmota_yank_ref"
    elif [[ $DRY_RUN == true ]]; then
        log_info "[DRY RUN] Would append '$require_line' to $loader"
    else
        backup_file "$loader"
        printf '\n-- yank @file#L12-15 references (gy / gY / <leader>yf)\n%s\n' \
            "$require_line" >> "$loader"
        log_success "Appended '$require_line' to $loader"
    fi

    log_info "Mappings: gy @repo/relative#L12, gY @/abs/path#L12, <leader>yl / <leader>yL same, <leader>yf path only"
}

# =============================================================================
# Marmota Configuration
# =============================================================================

configure_marmota() {
    if [[ $CONFIGURE_MARMOTA == false ]]; then
        return
    fi

    echo ""
    log_info "Configuring Marmota..."

    local marmota_config_dir="$HOME/.config/marmota"
    local marmota_config_file="$marmota_config_dir/config.toml"
    local script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    local default_config="$script_dir/src/marmota_config/config.toml"

    # Ensure directory exists
    if [[ $DRY_RUN == false ]]; then
        mkdir -p "$marmota_config_dir"
    fi

    # If config doesn't exist or is incomplete, copy the full default config
    if [[ ! -f "$marmota_config_file" ]] || ! grep -q "^border_top" "$marmota_config_file" 2>/dev/null; then
        if [[ -f "$default_config" ]]; then
            if [[ $DRY_RUN == true ]]; then
                log_info "[DRY RUN] Would copy default config to $marmota_config_file"
            else
                # Backup existing config if it exists
                if [[ -f "$marmota_config_file" ]]; then
                    local backup_file="$marmota_config_file.backup.$(date +%Y%m%d-%H%M%S)"
                    cp "$marmota_config_file" "$backup_file"
                    log_success "Backed up existing config to $backup_file"
                fi
                # Copy the full default config (which already has editor=nvim and zoxide_support=true)
                cp "$default_config" "$marmota_config_file"
                # Update second_editor to open nvim in new WezTerm tab
                if [[ "$(uname)" == "Darwin" ]]; then
                    sed -i '' 's/^second_editor.*=.*/second_editor = "wezterm cli spawn -- nvim"/' "$marmota_config_file"
                else
                    sed -i 's/^second_editor.*=.*/second_editor = "wezterm cli spawn -- nvim"/' "$marmota_config_file"
                fi
                log_success "Copied full default config to $marmota_config_file"
            fi
        else
            log_warning "Default config not found at $default_config"
            # Fallback: just set editor if we can't find default config
            if [[ $DRY_RUN == false ]]; then
                if [[ ! -f "$marmota_config_file" ]]; then
                    cat > "$marmota_config_file" << 'MINIMAL_CONFIG'
editor = "nvim"
second_editor = "wezterm cli spawn -- nvim"
zoxide_support = true
MINIMAL_CONFIG
                    log_success "Created minimal config with editor=nvim, second_editor opens nvim in new tab"
                fi
            fi
        fi
    else
        # Config exists and appears complete, just update editor and zoxide
        if [[ $DRY_RUN == true ]]; then
            log_info "[DRY RUN] Would update editor settings in $marmota_config_file"
        else
            # Update editor lines - e opens nvim, E opens nvim in new WezTerm tab
            if [[ "$(uname)" == "Darwin" ]]; then
                sed -i '' 's/^editor[[:space:]]*=.*/editor = "nvim"/' "$marmota_config_file"
                # Add second_editor if it doesn't exist
                if ! grep -q "^second_editor" "$marmota_config_file"; then
                    sed -i '' '/^editor[[:space:]]*=/a\
second_editor = "wezterm cli spawn -- nvim"
' "$marmota_config_file"
                else
                    sed -i '' 's/^second_editor.*=.*/second_editor = "wezterm cli spawn -- nvim"/' "$marmota_config_file"
                fi
                sed -i '' 's/^zoxide_support.*=.*/zoxide_support = true/' "$marmota_config_file"
            else
                sed -i 's/^editor[[:space:]]*=.*/editor = "nvim"/' "$marmota_config_file"
                # Add second_editor if it doesn't exist
                if ! grep -q "^second_editor" "$marmota_config_file"; then
                    sed -i '/^editor[[:space:]]*=/a second_editor = "wezterm cli spawn -- nvim"' "$marmota_config_file"
                else
                    sed -i 's/^second_editor.*=.*/second_editor = "wezterm cli spawn -- nvim"/' "$marmota_config_file"
                fi
                sed -i 's/^zoxide_support.*=.*/zoxide_support = true/' "$marmota_config_file"
            fi
            log_success "Updated editor=nvim, second_editor opens nvim in new tab, and enabled zoxide in $marmota_config_file"
        fi
    fi
}

# configure_marmota_keys brings Marmota's own keys up to date in your
# ~/.config/marmota/hotkeys.toml: a key that still has an old default gets
# today's (s for the session that needs you, z for the go to list), a key
# the file lacks is added, and a key you chose stays. The keys themselves
# are in src/marmota_config/hotkeys.toml, built into y, which does the
# writing (y --fix-hotkeys --fix-only); the file as it was is kept beside
# it. ./build.sh runs this after every build.
configure_marmota_keys() {
    if [[ $CONFIGURE_MARMOTA == false && $CONFIGURE_MICRO == false && $MARMOTA_KEYS == false ]]; then
        return
    fi

    local script_dir keys="$HOME/.config/marmota/hotkeys.toml" y
    script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    y="$script_dir/bin/y"
    if [[ ! -x $y ]]; then
        y="$(command -v y 2> /dev/null || true)"
    fi
    if [[ -z $y || ! -x $y ]]; then
        log_warning "Marmota's keys: y isn't built yet (./build.sh builds it, and runs this again)"
        return
    fi
    if [[ ! -f $keys ]]; then
        log_info "Marmota's keys: no $keys yet; y writes it, with today's keys, when it first runs"
        return
    fi
    if [[ $DRY_RUN == true ]]; then
        log_info "[DRY RUN] Would bring Marmota's keys up to date in $keys"
        return
    fi

    local before changed
    before="$(mktemp)"
    cp "$keys" "$before"
    "$y" --fix-hotkeys --fix-only > /dev/null 2>&1 || true
    if cmp -s "$before" "$keys"; then
        log_success "Marmota's keys are up to date in $keys"
        rm -f "$before"
        return
    fi
    local backup
    backup="$keys.backup.$(date +%Y%m%d-%H%M%S)"
    mv "$before" "$backup"
    # On one line, for build.sh, which shows only the lines that name Marmota
    changed="$(diff "$backup" "$keys" | sed -n 's/^> //p' | grep -v -E '^[[:space:]]*(#|$)' | paste -s -d ';' - | sed 's/;/; /g')"
    log_success "Marmota's keys brought up to date in $keys: ${changed:-its layout only} (as it was: $backup)"
}

# =============================================================================
# Summary
# =============================================================================

print_summary() {
    echo ""
    if [[ $NO_COLOR == false ]]; then
        echo -e "${bright_cyan}==========================================================${nc}"
        echo -e "${bright_green}  Setup Complete${nc}"
        echo -e "${bright_cyan}==========================================================${nc}"
    else
        echo "=========================================================="
        echo "  Setup Complete"
        echo "=========================================================="
    fi

    echo ""
    echo "Configured:"
    if [[ $CONFIGURE_WEZTERM == true ]]; then
        echo "  - WezTerm: ~/.wezterm.lua"
    fi
    if [[ $CONFIGURE_NEOVIM == true ]]; then
        echo "  - Neovim: ~/.config/nvim/lua/marmota_yank_ref.lua (yank @file#L refs)"
    fi
    if [[ $CONFIGURE_MARMOTA == true ]]; then
        echo "  - Marmota: ~/.config/marmota/config.toml"
    fi
    if [[ $CONFIGURE_MARMOTA == true || $CONFIGURE_MICRO == true || $MARMOTA_KEYS == true ]]; then
        echo "  - Marmota's keys: ~/.config/marmota/hotkeys.toml"
    fi
    if [[ $PATCH_CMD_K == true ]]; then
        echo "  - WezTerm: Cmd+K leaves Marmota alone (~/.wezterm.lua)"
    fi
    if [[ $CONFIGURE_WEZTERM == false && $CONFIGURE_NEOVIM == false && $CONFIGURE_MARMOTA == false ]]; then
        echo ""
        return
    fi

    echo ""
    echo "Next steps:"
    echo "  1. Restart WezTerm to apply new hotkeys"
    echo "  2. Marmota will now open files with nvim (e or E key)"
    echo "  3. In nvim, select lines and press gy to yank @repo/relative/file#L12-15 (gY: absolute)"
    echo ""
}

# =============================================================================
# Marmota's WezTerm look
# =============================================================================

# wezterm_look_block prints the block Marmota keeps in ~/.wezterm.lua: the
# pane you type in is the bright one, and the line between panes is blue on
# your color scheme. Your key bindings are left alone. There is no edge that
# follows the focus: WezTerm can only move one with set_config_overrides,
# which reloads the fonts, and every icon and CJK character in the panes was
# drawn garbled until they came back.
wezterm_look_block() {
    cat << 'LOOK_EOF'
-- >>> marmota >>>
-- Marmota's look, and its editor's keys (setup-macos-hotkeys.sh writes this
-- block, ./build.sh keeps it up to date; your settings above it are left as
-- they are)
do
  local wezterm = require 'wezterm'
  local split_blue = '#7aa2f7'

  -- The line between panes in blue, on your color scheme
  local name = config.color_scheme
  local scheme = name and ((config.color_schemes or {})[name] or wezterm.color.get_builtin_schemes()[name])
  if scheme then
    local blue = {}
    for k, v in pairs(scheme) do
      blue[k] = v
    end
    blue.split = split_blue
    config.color_schemes = config.color_schemes or {}
    config.color_schemes[name .. ' (blue splits)'] = blue
    config.color_scheme = name .. ' (blue splits)'
  else
    config.colors = config.colors or {}
    config.colors.split = split_blue
  end

  -- The pane you type in is the bright one
  config.inactive_pane_hsb = { saturation = 1.0, brightness = 0.7 }

  -- In micro, the editor Marmota opens files in, the Mac keys do what they
  -- do in a text field: each sends micro the key it knows for that. In any
  -- other program a key does what it did before: your own binding above,
  -- WezTerm's own, or nothing.
  local editor_keys = {
    { 's', 'CMD', '\x13' }, -- save
    { 'z', 'CMD', '\x1a' }, -- undo
    { 'z', 'CMD|SHIFT', '\x19' }, -- redo
    { 'c', 'CMD', '\x03' }, -- copy
    { 'c', 'CMD|SHIFT', '\x1bC' }, -- copy the file and lines as @file#L3-9
    { 'x', 'CMD', '\x18' }, -- cut
    { 'a', 'CMD', '\x1ba' }, -- select all
    { 'f', 'CMD', '\x06' }, -- find
    { 'g', 'CMD', '\x1bg' }, -- go to a line or a place
    { 'g', 'CMD|SHIFT', '\x1bG' }, -- select up to one
    { 'UpArrow', 'CMD', '\x1b[1;5A' }, -- start of the file
    { 'DownArrow', 'CMD', '\x1b[1;5B' }, -- end of the file
    { 'LeftArrow', 'CMD|SHIFT', '\x1b[1;6D' }, -- select to the start of the line
    { 'RightArrow', 'CMD|SHIFT', '\x1b[1;6C' }, -- select to the end of the line
    { 'UpArrow', 'CMD|SHIFT', '\x1b[1;6A' }, -- select to the start of the file
    { 'DownArrow', 'CMD|SHIFT', '\x1b[1;6B' }, -- select to the end of the file
    { 'p', 'CMD', '\x1bp' }, -- open a file by name
    { 'f', 'CMD|SHIFT', '\x1bF' }, -- search every file
    { 'f', 'CMD|OPT', '\x1br' }, -- fuzzy search in this file
    { 'o', 'CMD|SHIFT', '\x1bo' }, -- go to a heading or function
    { '/', 'CMD', '\x1b/' }, -- comment the line, or take its comment off
    -- the keys' page (F1); elsewhere cmd+H hides WezTerm, as it did
    { 'h', 'CMD', '\x1bOP', wezterm.action.HideApplication },
    -- close the file, tab or pane, the last one micro itself (ctrl+Q);
    -- elsewhere cmd+W closes WezTerm's tab, as it did
    { 'w', 'CMD', '\x11', wezterm.action.CloseCurrentTab { confirm = true } },
    { 'l', 'CMD', '\x1bl' }, -- ask a session about this file
    { 'l', 'CMD|SHIFT', '\x1bL' }, -- pick the session, then ask
    { 'k', 'CMD', '\x1bk' }, -- have the session change the selected lines
    { 'Enter', 'CMD', '\x1b\r' }, -- put the last reply at the cursor
    { 'Enter', 'SHIFT', '\n' }, -- a new line in the box a session is asked in (ctrl+J)
    { 'j', 'CMD', '\x1bj' }, -- show the replies, or put them away
    { 'o', 'CMD', '\x1bOQ' }, -- open the session under the editor, to answer what it asks (F2)
    -- put micro away, as it is, and go back to Marmota, where b brings it
    -- back (F3); elsewhere cmd+M hides WezTerm's window, as it did
    { 'm', 'CMD', '\x1bOR', wezterm.action.Hide },
    -- back to where the cursor was, and forward again; elsewhere these are
    -- WezTerm's own keys for a smaller font, which they stay
    { '-', 'CTRL', '\x1bh', wezterm.action.DecreaseFontSize },
    { '-', 'CTRL|SHIFT', '\x1bH', wezterm.action.DecreaseFontSize },
  }
  -- In a session's prompt, whichever agent's (Claude Code, Codex, agy, or
  -- any program Marmota's tmux runs), the Mac keys of a text field send the
  -- keys every one of them knows for that, a shell's (readline's). Moving
  -- and deleting by word then go by the system's words in a line of
  -- Chinese, Japanese or Korean, which Marmota's tmux sees to for every
  -- session alike (y prompt-word): each agent's own rule takes a whole
  -- sentence for one word, and ctrl+W, which option+backspace is often set
  -- to send, deletes back to a space.
  local agent_keys = {
    { 'Backspace', 'CMD', '\x15' }, -- delete to the line's start (ctrl+U)
    { 'Delete', 'CMD', '\x0b' }, -- delete to its end (ctrl+K)
    { 'LeftArrow', 'CMD', '\x01' }, -- to the line's start (ctrl+A)
    { 'RightArrow', 'CMD', '\x05' }, -- to its end (ctrl+E)
    -- delete the word before the cursor (alt+backspace), and after it (alt+D)
    { 'Backspace', 'OPT', '\x1b\x7f', wezterm.action.SendKey { key = 'Backspace', mods = 'ALT' } },
    { 'Delete', 'OPT', '\x1bd', wezterm.action.SendKey { key = 'Delete', mods = 'ALT' } },
    -- a word back (alt+B) and on (alt+F)
    { 'LeftArrow', 'OPT', '\x1bb', wezterm.action.SendKey { key = 'LeftArrow', mods = 'ALT' } },
    { 'RightArrow', 'OPT', '\x1bf', wezterm.action.SendKey { key = 'RightArrow', mods = 'ALT' } },
  }
  local function mods_of(mods)
    local set = {}
    for m in (mods or ''):gmatch('[^|]+') do
      m = m:upper():gsub('^SUPER$', 'CMD'):gsub('^ALT$', 'OPT'):gsub('^META$', 'OPT')
      set[#set + 1] = m
    end
    table.sort(set)
    return table.concat(set, '|')
  end
  -- A pane that shows tmux, as the one beside Marmota shows a session: tmux
  -- says what runs in the window each of its clients shows, and the client
  -- on this pane's terminal is this pane's.
  local function tmux_shows(pane)
    local found, info, tty = pcall(function()
      return pane:get_foreground_process_info(), pane:get_tty_name()
    end)
    if not found or not info or not tty then
      return ''
    end
    local ask = { info.executable or 'tmux' }
    local argv = info.argv or {}
    for i, word in ipairs(argv) do
      if (word == '-L' or word == '-S') and argv[i + 1] then -- the server it is a client of
        ask[#ask + 1] = word
        ask[#ask + 1] = argv[i + 1]
        break
      end
    end
    for _, word in ipairs({ 'list-clients', '-F', '#{client_tty} #{pane_current_command}' }) do
      ask[#ask + 1] = word
    end
    local ran, ok, out = pcall(wezterm.run_child_process, ask)
    if not ran or not ok then
      return ''
    end
    for line in (out or ''):gmatch('[^\n]+') do
      local client, program = line:match('^(%S+) (.*)$')
      if client == tty then
        return program
      end
    end
    return ''
  end
  -- program_of is the program a pane runs, by name: the terminal's
  -- foreground job, or what tmux shows in the pane.
  local function program_of(pane)
    local name = (pane:get_foreground_process_name() or ''):match('[^/\\]+$') or ''
    if name == 'tmux' then
      return tmux_shows(pane)
    end
    return name
  end
  -- micro is the pane's program when it runs as the terminal's foreground
  -- job: by itself in a pane, or started by Marmota (e) or through
  -- ~/.config/micro/plug/marmota/edit (Claude Code's ctrl+G), which run it so.
  local function in_editor(pane)
    return program_of(pane) == 'micro'
  end
  -- An agent runs a session's prompt in a pane that shows Marmota's tmux,
  -- whatever the agent: its program is a tmux client started on Marmota's
  -- config, where every session Marmota starts runs. By itself in a pane an
  -- agent is known by name: Claude Code as claude, as claude.exe when npm
  -- installed it, or under its version's number, as its own installer
  -- names the program; agy; Codex, under node when npm installed it. An
  -- editor keeps keys of its own: micro Marmota's, vim its own.
  local editors = { micro = true, vi = true, vim = true, nvim = true }
  local agents = { claude = true, ['claude.exe'] = true, codex = true, agy = true }
  local function in_agent(pane)
    local name = program_of(pane)
    if editors[name] then
      return false
    end
    if agents[name] or name:match('^%d+%.%d+%.%d+$') then
      return true
    end
    local found, info = pcall(function()
      return pane:get_foreground_process_info()
    end)
    local argv = found and info and info.argv or {}
    for i, word in ipairs(argv) do
      if word == '-f' and (argv[i + 1] or ''):match('/marmota/tmux%.conf$') then
        return true
      end
    end
    return name == 'node' and (argv[2] or ''):match('codex[^/]*$') ~= nil
  end
  config.keys = config.keys or {}
  local bound_keys = {}
  for _, k in ipairs(editor_keys) do
    bound_keys[#bound_keys + 1] = { k, in_editor }
  end
  for _, k in ipairs(agent_keys) do
    bound_keys[#bound_keys + 1] = { k, in_agent }
  end
  for _, each in ipairs(bound_keys) do
    local k, there = each[1], each[2]
    local otherwise = k[4] -- what WezTerm does with the key by itself
    for i, bound in ipairs(config.keys) do
      if bound.key == k[1] and mods_of(bound.mods) == mods_of(k[2]) then
        otherwise = bound.action
        table.remove(config.keys, i)
        break
      end
    end
    table.insert(config.keys, {
      key = k[1],
      mods = k[2],
      action = wezterm.action_callback(function(window, pane)
        if there(pane) then
          window:perform_action(wezterm.action.SendString(k[3]), pane)
        elseif otherwise then
          window:perform_action(otherwise, pane)
        end
      end),
    })
  end

  -- cmd+click opens a link where a program takes the mouse, as Marmota
  -- does: WezTerm opens it, and the program isn't told of the click. A
  -- session's preview in Marmota draws its links so (web addresses, and
  -- files the session works on). Elsewhere a click goes on as before.
  config.mouse_bindings = config.mouse_bindings or {}
  table.insert(config.mouse_bindings, {
    event = { Down = { streak = 1, button = 'Left' } },
    mods = 'CMD',
    mouse_reporting = true,
    action = wezterm.action.Nop,
  })
  table.insert(config.mouse_bindings, {
    event = { Up = { streak = 1, button = 'Left' } },
    mods = 'CMD',
    mouse_reporting = true,
    action = wezterm.action.OpenLinkAtMouseCursor,
  })
  -- A link to a file on this computer, file:///path#L12 as Marmota writes
  -- it, opens at its line: clicked in Marmota, in Marmota's editor in its
  -- place, as e opens a file (WezTerm pastes the file and line into
  -- Marmota after a mark it knows: open_link.go); elsewhere in micro, in a
  -- pane on the right. Any other link opens as WezTerm opens it.
  local function unescape(s)
    return (s:gsub('%%(%x%x)', function(h)
      return string.char(tonumber(h, 16))
    end))
  end
  wezterm.on('open-uri', function(window, pane, uri)
    local path, line = uri:match('^file://(/[^#]*)#L(%d+)$')
    if not path then
      path = uri:match('^file://(/[^#]*)$')
    end
    if not path then
      return
    end
    path = unescape(path)
    local program = (pane:get_foreground_process_name() or ''):match('([^/]+)$')
    if program == 'y' then
      pane:send_paste('\u{F8FF}marmota-open\u{F8FF}' .. path .. '\n' .. (line or ''))
      return false
    end
    local args = { os.getenv('SHELL') or '/bin/zsh', '-lc', 'exec micro "$@"', 'micro', path }
    if line then
      table.insert(args, '+' .. line)
    end
    pane:split { direction = 'Right', size = 0.5, args = args, cwd = path:match('^(.*)/') }
    return false
  end)
end
-- <<< marmota <<<
LOOK_EOF
}

# ensure_wezterm_look puts Marmota's block in ~/.wezterm.lua, or brings it up
# to date: before the file's last "return config", the old block taken out.
# The file is backed up first when it changes.
ensure_wezterm_look() {
    local wezterm_config="$HOME/.wezterm.lua"
    if [[ ! -f "$wezterm_config" ]]; then
        return
    fi
    if ! grep -q '^return config' "$wezterm_config"; then
        log_warning "$wezterm_config doesn't end in 'return config': Marmota's look isn't added (put this before your return):"
        wezterm_look_block
        return
    fi
    local new
    new="$(mktemp)"
    local block
    block="$(mktemp)"
    wezterm_look_block > "$block"
    awk -v blockfile="$block" '
        NR == FNR { if ($0 ~ /^return config/) last = FNR; next }
        /^-- >>> marmota >>>/ { skip = 1; next }
        skip { if ($0 ~ /^-- <<< marmota <<</) { skip = 0; after = 1 } next }
        # the blank lines after the old block go with it
        after && /^[ \t]*$/ { next }
        { after = 0 }
        FNR == last {
            while ((getline line < blockfile) > 0) print line
            print ""
        }
        { print }
    ' "$wezterm_config" "$wezterm_config" > "$new"
    rm -f "$block"
    if cmp -s "$new" "$wezterm_config"; then
        rm -f "$new"
        log_success "Marmota's WezTerm look is up to date"
        return
    fi
    if [[ $DRY_RUN == true ]]; then
        rm -f "$new"
        log_info "[DRY RUN] Would add Marmota's look to $wezterm_config"
        return
    fi
    backup_file "$wezterm_config"
    cat "$new" > "$wezterm_config"
    rm -f "$new"
    log_success "Marmota's look is in $wezterm_config; WezTerm reloads it by itself"
}

# =============================================================================
# micro, as Marmota's editor
# =============================================================================

# configure_micro makes micro the editor Marmota opens files in: a terminal
# editor without modes, where the Mac's keys do what they do in a text field
# (the block in ~/.wezterm.lua sends them, see wezterm_look_block). ./build.sh
# runs this each time, so a computer is set up once Marmota is built on it.
#
# Marmota's settings and keys for micro come from scripts/micro and are
# merged into yours: a setting or key of your own that Marmota doesn't set
# stays; one it does set is Marmota's, the file backed up first when that
# changes it. Marmota's config gets editor = "micro" while its editor is still
# the nvim it started with, and E micro in a new tab while it is still nvim
# in one; an editor you chose yourself is left alone. $EDITOR becomes micro
# too (configure_shell_editor).
configure_micro() {
    if [[ $CONFIGURE_MICRO == false ]]; then
        return
    fi
    echo ""
    log_info "Making micro Marmota's editor..."

    local script_dir
    script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    local source_dir="$script_dir/scripts/micro"
    local micro_dir="${MICRO_CONFIG_HOME:-$HOME/.config/micro}"

    # micro, and what its searches run: fzf, ripgrep and bat for MicroOmni,
    # universal-ctags for the jump to a heading or function
    local tool
    for tool in micro:micro fzf:fzf rg:ripgrep bat:bat; do
        if command -v "${tool%%:*}" &> /dev/null; then
            continue
        fi
        if [[ $DRY_RUN == true ]]; then
            log_info "[DRY RUN] Would install ${tool##*:}"
        elif command -v brew &> /dev/null; then
            log_info "Installing ${tool##*:} for micro..."
            brew install "${tool##*:}" > /dev/null 2>&1 || log_warning "Could not install ${tool##*:}"
        else
            log_warning "micro: ${tool##*:} is missing and there is no Homebrew to install it with"
        fi
    done
    if ! ctags --version 2> /dev/null | grep -q "Universal Ctags"; then
        if [[ $DRY_RUN == true ]]; then
            log_info "[DRY RUN] Would install universal-ctags"
        elif command -v brew &> /dev/null; then
            log_info "Installing universal-ctags for micro..."
            brew install universal-ctags > /dev/null 2>&1 || log_warning "Could not install universal-ctags"
        fi
    fi

    if [[ $DRY_RUN == true ]]; then
        log_info "[DRY RUN] Would merge Marmota's settings, keys and plugin for micro into $micro_dir"
        return
    fi
    mkdir -p "$micro_dir/plug"
    local file changed=false
    for file in settings.json bindings.json; do
        case "$(merge_micro_json "$source_dir/$file" "$micro_dir/$file")" in
            same) ;;
            added) changed=true ;;
            replaced)
                changed=true
                log_info "micro: $file had other values for keys Marmota sets; yours are in the backup beside it"
                ;;
            *) log_warning "micro: could not write $micro_dir/$file" ;;
        esac
    done
    if ! diff -rq "$source_dir/marmota" "$micro_dir/plug/marmota" > /dev/null 2>&1; then
        rm -rf "$micro_dir/plug/marmota"
        cp -R "$source_dir/marmota" "$micro_dir/plug/marmota"
        changed=true
    fi
    if command -v micro &> /dev/null; then
        local plugin
        for plugin in jump MicroOmni; do
            if [[ ! -d "$micro_dir/plug/$plugin" ]]; then
                if MICRO_CONFIG_HOME="$micro_dir" micro -plugin install "$plugin" > /dev/null 2>&1; then
                    changed=true
                else
                    log_warning "Could not install micro's $plugin plugin"
                fi
            fi
        done
    fi
    if [[ $changed == true ]]; then
        log_success "micro has Marmota's settings, keys and plugins in $micro_dir"
    else
        log_success "micro's settings, keys and plugins are up to date"
    fi

    local marmota_config_file="$HOME/.config/marmota/config.toml"
    if [[ ! -f "$marmota_config_file" && -f "$script_dir/src/marmota_config/config.toml" ]]; then
        mkdir -p "$(dirname "$marmota_config_file")"
        cp "$script_dir/src/marmota_config/config.toml" "$marmota_config_file"
    fi
    if [[ ! -f "$marmota_config_file" ]]; then
        log_warning "No $marmota_config_file: Marmota's editor isn't set"
        return
    fi
    local editor
    editor="$(sed -n "s/^editor[[:space:]]*=[[:space:]]*[\"']\\{0,1\\}\\([^\"']*\\)[\"']\\{0,1\\}[[:space:]]*$/\\1/p" "$marmota_config_file" | head -n 1)"
    case "$editor" in
        micro)
            log_success "Marmota's editor is micro"
            ;;
        "" | nvim)
            backup_file "$marmota_config_file"
            sed -i.tmp -e 's/^editor[[:space:]]*=.*/editor = "micro"/' "$marmota_config_file"
            rm -f "$marmota_config_file.tmp"
            grep -q '^editor[[:space:]]*=' "$marmota_config_file" || printf '\neditor = "micro"\n' >> "$marmota_config_file"
            log_success "Marmota opens files in micro, in its own place (e)"
            ;;
        *)
            log_info "Marmota's editor is $editor, as you set it: micro is ready when you want it (editor = \"micro\")"
            ;;
    esac
    # E opened nvim in a new tab (or neovide, the first default): micro there
    # too, unless you set another
    if grep -q -E "^second_editor[[:space:]]*=[[:space:]]*[\"'](wezterm cli spawn -- nvim|neovide)[\"']" "$marmota_config_file"; then
        sed -i.tmp -e 's/^second_editor[[:space:]]*=.*/second_editor = "wezterm cli spawn -- micro"/' "$marmota_config_file"
        rm -f "$marmota_config_file.tmp"
        log_success "E opens files in micro in a new tab"
    fi

    configure_shell_editor "$micro_dir/plug/marmota/edit"
}

# configure_shell_editor makes micro the editor of programs that open
# $EDITOR in their own place, as Claude Code does on ctrl+G: EDITOR names
# $1, which runs micro so that WezTerm sees it as the pane's program and
# sends it the Mac's keys. It goes in ~/.zshenv, not .zshrc: the sessions
# Marmota starts run through "zsh -c", which reads only that. An EDITOR you
# set there yourself stays, unless it is nvim, what Marmota set before.
configure_shell_editor() {
    local edit="$1"
    local zshenv="$HOME/.zshenv"
    local shown="${edit/#$HOME/\$HOME}"
    local begin="# >>> marmota editor >>>" end="# <<< marmota editor <<<"
    local block
    block="$(printf '%s\n%s\n%s\n%s\n%s' "$begin" \
        "# micro for programs that open an editor, such as Claude Code (ctrl+G) and git:" \
        "# written by Marmota's setup-macos-hotkeys.sh --micro" \
        "export EDITOR=\"$shown\"" "$end")"

    local theirs=""
    if [[ -f "$zshenv" ]]; then
        theirs="$(awk -v begin="$begin" -v end="$end" '
            $0 == begin { skip = 1; next }
            $0 == end { skip = 0; next }
            !skip && /^[[:space:]]*export[[:space:]]+EDITOR=/ { print }
        ' "$zshenv" | tail -n 1 | sed -e 's/^[[:space:]]*export[[:space:]]*EDITOR=//' -e "s/[\"']//g")"
    fi
    if [[ -n "$theirs" && "$theirs" != "nvim" ]]; then
        log_info "\$EDITOR is $theirs in $zshenv, as you set it: micro for Claude Code is EDITOR=\"$shown\""
        return
    fi

    local new
    new="$(mktemp)"
    if [[ -f "$zshenv" ]]; then
        # without the old block, and without the nvim Marmota set before
        awk -v begin="$begin" -v end="$end" '
            $0 == begin { skip = 1; next }
            $0 == end { skip = 0; next }
            skip { next }
            /^[[:space:]]*export[[:space:]]+EDITOR=["\047]?nvim["\047]?[[:space:]]*$/ { next }
            { print }
        ' "$zshenv" > "$new"
        # one empty line before the block, none doubled at the end
        printf '%s\n' "$(cat "$new")" > "$new.trimmed" && mv "$new.trimmed" "$new"
        [[ -s "$new" && "$(cat "$new")" != "" ]] && printf '\n' >> "$new"
        [[ "$(cat "$new")" == "" ]] && : > "$new"
    fi
    printf '%s\n' "$block" >> "$new"
    if [[ -f "$zshenv" ]] && cmp -s "$new" "$zshenv"; then
        rm -f "$new"
        log_success "\$EDITOR is micro for Claude Code and other programs"
        return
    fi
    if [[ $DRY_RUN == true ]]; then
        rm -f "$new"
        log_info "[DRY RUN] Would set \$EDITOR to micro in $zshenv"
        return
    fi
    backup_file "$zshenv"
    cat "$new" > "$zshenv"
    rm -f "$new"
    log_success "\$EDITOR is micro in $zshenv: Claude Code's ctrl+G opens it, in sessions started from now on"
    if [[ "$(basename "${SHELL:-zsh}")" != "zsh" ]]; then
        log_info "Your shell is ${SHELL}: set EDITOR=\"$shown\" where it reads its environment too"
    fi
}

# merge_micro_json merges Marmota's file for micro, $1, into yours, $2, and
# prints what it did: same, added (keys of Marmota's that weren't there) or
# replaced (a key of yours had another value: the file is backed up first).
merge_micro_json() {
    local source="$1" target="$2"
    if [[ ! -s "$target" ]]; then
        cp "$source" "$target" && echo added
        return
    fi
    if ! command -v python3 &> /dev/null; then
        cmp -s "$source" "$target" && { echo same; return; }
        backup_file "$target" > /dev/null
        cp "$source" "$target" && echo replaced
        return
    fi
    local verdict
    verdict="$(python3 - "$source" "$target" << 'MERGE_EOF'
import json, sys
ours = json.load(open(sys.argv[1]))
try:
    theirs = json.load(open(sys.argv[2]))
except ValueError:
    theirs = None
if not isinstance(theirs, dict):
    print("replaced")
    sys.exit()
merged = dict(theirs)
verdict = "same"
for key, value in ours.items():
    if key not in theirs:
        verdict = "added" if verdict == "same" else verdict
    elif theirs[key] != value:
        verdict = "replaced"
    merged[key] = value
if verdict != "same":
    json.dump(merged, open(sys.argv[2] + ".marmota-new", "w"), indent=4, ensure_ascii=False)
    open(sys.argv[2] + ".marmota-new", "a").write("\n")
print(verdict)
MERGE_EOF
)"
    case "$verdict" in
        same)
            echo same
            ;;
        added)
            mv "$target.marmota-new" "$target" && echo added
            ;;
        replaced)
            backup_file "$target" > /dev/null
            if [[ -f "$target.marmota-new" ]]; then
                mv "$target.marmota-new" "$target"
            else
                cp "$source" "$target"
            fi
            echo replaced
            ;;
    esac
}

# =============================================================================
# Main
# =============================================================================

main() {
    parse_args "$@"

    print_banner

    if [[ $DRY_RUN == true ]]; then
        log_warning "DRY RUN MODE - No changes will be made"
        echo ""
    fi

    configure_wezterm
    patch_wezterm_cmd_k
    if [[ $CONFIGURE_WEZTERM == true || $PATCH_CMD_K == true || $WEZTERM_LOOK == true ]]; then
        ensure_wezterm_look
    fi
    configure_neovim
    configure_marmota
    configure_marmota_keys
    configure_micro

    if [[ $DRY_RUN == false ]]; then
        print_summary
    else
        echo ""
        log_info "Dry run complete. Run without --dry-run to apply changes."
    fi
}

main "$@"
