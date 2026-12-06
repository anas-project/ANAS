package Anas::LLNG::DirectoryWatch;

use strict;
use warnings;
use JSON qw(decode_json);
require DirectoryJournal;

sub new {
    my ($class, %args) = @_;
    my $state = Anas::LLNG::DirectoryJournal->load($args{state} . '/pending.json');
    my $cursor = {cursor => 0, reconciled => 0};
    if (open my $fh, '<', $args{state} . '/cursor.json') {
        local $/;
        my $saved = eval {decode_json(<$fh>)};
        $cursor = $saved if !$@ && ref($saved) eq 'HASH'
            && ($saved->{cursor} // '') =~ /^[0-9]+$/ && ($saved->{reconciled} // '') =~ /^[0-9]+$/;
        close $fh;
    }
    my $queued = ref($state->{queued}) eq 'HASH' ? $state->{queued} : {};
    return bless {%args, pending => $state->{pending}, limitations => $state->{limitations} // {},
        queued => $queued, retry => {}, %$cursor, last_attempt => 0}, $class;
}

sub savePending {
    my ($self) = @_;
    my %queued = map {$_ => $self->{queued}->{$_}} grep {exists $self->{pending}->{$_}} keys %{$self->{queued}};
    $self->{queued} = \%queued;
    Anas::LLNG::DirectoryJournal->save($self->{state} . '/pending.json',
        {cursor => 0, reconciled => 0, pending => $self->{pending}, limitations => $self->{limitations},
            queued => $self->{queued}});
}

sub saveCursor {
    my ($self) = @_;
    Anas::LLNG::DirectoryJournal->save($self->{state} . '/cursor.json',
        {cursor => $self->{cursor}, reconciled => $self->{reconciled}});
}

# Exception text never carries tokens or directory values; keep only fixed
# messages raised by this module and classify anything else.
sub errorClass {
    my ($error) = @_;
    my ($line) = split /\n/, ($error // '');
    $line =~ s/ at \S+ line \d+\.?$// if defined $line;
    return defined($line) && $line =~ /\A[a-z][a-z \/-]{0,80}\z/ ? $line : 'unclassified failure';
}

sub tick {
    my ($self, $now) = @_;
    my $batch = $self->{journal}->snapshot($self->{cursor});
    my $changed = $batch->{gap} || grep {$self->{journal}->relevant($_)} @{$batch->{rows}};
    $self->{first_event} //= $now if $changed;
    my $due = !$self->{reconciled} || $now - $self->{reconciled} >= 300
        || ($changed && $now - $self->{first_event} >= 2);
    # Ordinary logouts that failed in the portal join the same durable plan.
    my $logouts = $self->{adapter}->can('takeLogouts') ? $self->{adapter}->takeLogouts : {};
    if (%$logouts) {
        for my $file (sort keys %$logouts) {
            my ($name) = $file =~ m{([0-9a-f]{32})\.json\z};
            my %action = %{$logouts->{$file}};
            my $queued = delete $action{queued};
            $self->{pending}->{'logout:' . $name} = \%action;
            $self->{queued}->{'logout:' . $name} //= $queued // $now;
        }
        $self->savePending;
        unlink $_ for keys %$logouts;
    }
    my @ready = grep {($self->{retry}->{$_}->{next} // 0) <= $now} keys %{$self->{pending}};
    return if ($self->{last_attempt} && $now - $self->{last_attempt} < 5);
    return unless $due || @ready || $batch->{cursor} != $self->{cursor};
    $self->{last_attempt} = $now;
    if ($due) {
        # Reconcile even when an earlier application's callback is failing so
        # that another account's disable event is not blocked behind it.
        my $plan = $self->{adapter}->plan;
        for my $key (keys %$plan) {
            # Preserve failed notifications across directory re-enablement.
            # Retry the captured security cutoff, even if the directory has
            # changed again or delivery was offline for several reconciles.
            next if exists($plan->{$key}->{policy_cutoff}) && $self->{pending}->{$key};
            $self->{pending}->{$key} = $plan->{$key};
            $self->{queued}->{$key} //= $now;
        }
        $self->savePending;
        # The persisted plan now owns every consequence of these events. A
        # failing receiver is retried from it and must not hold the cursor
        # (docs/architecture/iam-logout-revocation.md section 5.4).
        $self->{cursor} = $batch->{cursor};
        $self->{reconciled} = $now;
        delete $self->{first_event};
        $self->saveCursor;
    } elsif (!$changed && $batch->{cursor} != $self->{cursor}) {
        # Irrelevant attribute changes need no plan.
        $self->{cursor} = $batch->{cursor};
        $self->saveCursor;
    }
    # Persisting the plan precedes all mutations. Revoke native grants first;
    # callbacks can then be retried without leaving access/refresh tokens live.
    my @keys = sort {
        ($self->{pending}->{$a}->{type} eq 'notify') <=> ($self->{pending}->{$b}->{type} eq 'notify') || $a cmp $b
    } grep {($self->{retry}->{$_}->{next} // 0) <= $now} keys %{$self->{pending}};
    my $failed = 0;
    for my $key (@keys) {
        my $result;
        my $ok = eval {$result = $self->{adapter}->apply($self->{pending}->{$key}); 1};
        if ($ok) {
            if (ref($result) eq 'HASH' && $result->{limitation}) {
                $self->{limitations}->{$result->{limitation}} = {reason => 'no-backchannel', last_seen => $now};
                $self->{log}->("directory revoke skipped for $result->{limitation}: no background logout");
            }
            delete $self->{pending}->{$key};
            delete $self->{retry}->{$key};
        } else {
            $failed++;
            # Exponential backoff per item, 5 s doubling to 5 min. Each retry
            # signs a fresh logout token with the original event timestamp.
            my $attempts = ++$self->{retry}->{$key}->{attempts};
            $self->{retry}->{$key}->{next} = $now + ($attempts > 6 ? 300 : 5 * 2 ** ($attempts - 1));
            $self->{last_error} = {at => $now, error => errorClass($@)};
        }
    }
    $self->savePending;
    $self->{log}->('directory reconcile committed') if $due;
    $self->{log}->('directory revoke pending; retry scheduled') if $failed;
    my @queued = sort {$a <=> $b} values %{$self->{queued}};
    Anas::LLNG::DirectoryJournal->save($self->{state} . '/health.json',
        {checked => $now, pending => scalar(keys %{$self->{pending}}), cursor => $self->{cursor},
            oldest_pending => (@queued ? $queued[0] : undef), last_error => $self->{last_error},
            limited_clients => [sort keys %{$self->{limitations}}]});
}

1;
