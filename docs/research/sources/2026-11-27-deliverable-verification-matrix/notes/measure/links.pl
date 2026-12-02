use File::Spec; use File::Basename;
my %t; open T,"<",shift; while(<T>){chomp;$t{$_}=1; my $d=$_; while($d=~s{/[^/]*$}{}){$t{"$d/"}=1}}
while(<>){ my $f=$ARGV; my $dir=dirname($f);
  while(/\]\(([^)\s#]+)(?:#[^)]*)?\)/g){ my $l=$1; next if $l=~m{^(https?:|mailto:|/|<)}; 
    my $p=File::Spec->canonpath("$dir/$l"); 1 while $p=~s{(^|/)(?!\.\./)[^/]+/\.\.(/|$)}{$1}; $p=~s{^\./}{};
    my $ok = ($t{$p}||$t{"$p/"}) ? "ok":"broken"; print "$f\t$.\t$l\t$ok\n" } } continue { close ARGV if eof }
