function sec(t,  a){split(t,a,":");return a[1]*3600+a[2]*60+a[3]}
BEGIN{FS="\t"}
FNR==NR{ hn++; ht[hn]=sec($1); hc[hn]=$2; hs[hn]=$3; hk[hn]=$4; hh[hn]=$5; used[hn]=0; next}
{ if($3=="build-floor-retake"){ rt_n++; rt_s+=$6; rt_o[$5]++; next }
  hostn++; hosts+=$6; oc[$5]++; os[$5]+=$6
  if($5!="acquired") next
  g=sec($1); best=0
  for(i=1;i<=hn;i++){ if(!used[i] && hc[i]==$2 && hs[i]==$3 && hk[i]==$4){ d=(ht[i]-hh[i]/1000)-g; if(d<0)d=-d; if(d<3){best=i;break} } }
  if(best){used[best]=1; cl=(hh[best]>=300000)?"heavy":"light"} else cl="nohold"
  n[cl]++; s[cl]+=$6; nk[cl" "$3]++; sk[cl" "$3]+=$6
  if(cl=="nohold") print "NOHOLD", $0
}
END{
 print "retake rows",rt_n,rt_s; for(o in rt_o)print " retake",o,rt_o[o]
 print "host rows",hostn,hosts; for(o in oc)print " outcome",o,oc[o],os[o]
 for(c in n)print "class",c,n[c],s[c],s[c]/n[c]
 for(c in nk)print "by",c,nk[c],sk[c],sk[c]/nk[c]
 for(i=1;i<=hn;i++) if(!used[i]) print "HELD unmatched", ht[i], hc[i], hs[i], hk[i]
}
