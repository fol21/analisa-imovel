NR == 1 {
	if ($1 != "mode:") {
		print "Invalid coverage profile" > "/dev/stderr"
		exit 1
	}
	next
}
{
	total += $(NF - 1)
	if ($NF > 0) {
		covered += $(NF - 1)
	}
}
END {
	if (total == 0) {
		print "Coverage profile contains no statements" > "/dev/stderr"
		exit 1
	}
	printf "Statement coverage: %.2f%% (%d/%d)\n", 100 * covered / total, covered, total
	if (100 * covered <= 80 * total) {
		print "Coverage must be above 80%" > "/dev/stderr"
		exit 1
	}
}
