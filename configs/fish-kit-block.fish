# envctl:managed:start
# fish kit block (ambiente-desktop-cachyos 09-dev/config.fish, merged 22/11):
# preserves /usr/share/cachyos-fish-config/cachyos-config.fish (distro theme)
# and adds the kit layer. Merged with script_sections: never overwrite the
# whole file, only this block is managed.
if status is-interactive
    set -gx EDITOR micro
    set -gx VISUAL micro
    set -gx BAT_THEME TwoDark
    set -gx DELTA_PAGER "less -R"
    set -gx FZF_DEFAULT_COMMAND 'fd --type f --hidden --exclude .git'
    set -gx FZF_DEFAULT_OPTS '--height 40% --layout=reverse --border'
    fish_add_path ~/.local/bin ~/go/bin ~/.local/share/pnpm/bin
    abbr -a -- ll 'ls -lh'
    abbr -a -- la 'ls -lah'
    abbr -a -- df 'df -h'
    abbr -a -- mkcd 'mkdir -p $argv; and cd $argv'
    function es --description "busca por nome (plocate + fd)"
        plocate -i "$argv" 2>/dev/null | head -n 50; or fd -i "$argv" ~ /mnt/games /mnt/ROMS 2>/dev/null | head -n 50
    end
    function dl --description "download multi-conexao"
        argparse 'c/connections=' 'o/outdir=' -- $argv; or return
        set -q _flag_connections; or set _flag_connections 8
        aria2c -x$_flag_connections -s$_flag_connections -k1M -c $argv
    end
    function medir-banda --description "mede throughput de URL"
        python3 -c "import time,urllib.request,sys;u=sys.argv[1];t=time.time();n=0;f=urllib.request.urlopen(u);print('baixando...');[exec('n:=n+len(c)') for c in iter(lambda:f.read(1024*1024),b'')];d=time.time()-t;print(f'{n/1048576:.1f} MB em {d:.1f}s = {n/1048576/d/125*100:.1f}% de 1Gbps')" $argv
    end
end
# envctl:managed:end
# envctl:user:start
# Distro base (keep first): CachyOS fish theme/abbrs. The kit block above
# layers on top and never replaces this line.
# source /usr/share/cachyos-fish-config/cachyos-config.fish
# envctl:user:end
