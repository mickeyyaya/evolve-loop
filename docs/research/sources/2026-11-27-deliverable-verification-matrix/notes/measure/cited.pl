# usage: perl cited.pl files... ; prints "file\tline\tname" for Test/Fuzz names inside backtick spans
while (<>) {
  my $f = $ARGV; my $l = $.;
  while (/`([^`]+)`/g) {
    my $span = $1;
    while ($span =~ /(?<![A-Za-z0-9_.])((?:Test|Fuzz|Benchmark)[A-Z0-9_][A-Za-z0-9_]*)/g) { print "$f\t$l\t$1\n"; }
  }
} continue { close ARGV if eof; }
