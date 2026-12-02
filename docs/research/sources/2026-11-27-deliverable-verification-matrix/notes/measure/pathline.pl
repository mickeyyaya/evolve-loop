my %t; open T,"<",shift; while(<T>){chomp;$t{$_}=1} my %len;
sub flen { my $p=shift; return $len{$p} if exists $len{$p}; open my $h,"<",$p or return $len{$p}=-1; my $n=0; $n++ while <$h>; close $h; $len{$p}=$n }
while(<>){ my $f=$ARGV;
  while(/(?<![A-Za-z0-9_\/.-])((?:go|docs|skills|agents|\.github|guidance|schemas|scripts|bin|\.evolve|internal|cmd|acs|pkg)\/[A-Za-z0-9_.\/-]+\.(?:go|md|json|yml|yaml|sh|txt|mjs|toml)):(\d+)/g){
    my($p,$l)=($1,$2); my $q=$p; if($q=~m{^(internal|cmd|acs|pkg)/}){$q="go/$q"}
    my $st; if(!$t{$q}){$st="absent"} else { my $n=flen($q); $st = ($l>$n)?"beyond_eof":"ok" }
    print "$f\t$.\t$q:$l\t$st\n";
  } } continue { close ARGV if eof }
