package Anas::LLNG::PolicyRecipients;

use strict;
use warnings;
use JSON qw(decode_json);
use Fcntl qw(:flock);
use Digest::SHA qw(sha256_hex);
use lib '/opt/anas';
require DirectoryJournal;

# Remember delivery recipients after their central login has ended. This is
# not a directory cache: every policy decision is read from LDAP by the worker.
# Only stable identity/client references and the last two policy flags persist.
sub new {
    my ($class, %args) = @_;
    return bless {dir => $args{dir} // '/var/lib/anas-dirwatch'}, $class;
}

sub key { sha256_hex($_[1] . "\0" . $_[2]) }

sub transaction {
    my ($self, $change) = @_;
    open my $lock, '>>', "$self->{dir}/policy-recipients.lock"
        or die "policy recipient lock unavailable\n";
    flock($lock, LOCK_EX) or die "policy recipient lock failed\n";
    my $path = "$self->{dir}/policy-recipients.json";
    my $records = {};
    if (-e $path) {
        open my $fh, '<', $path or die "policy recipients unavailable\n";
        local $/;
        my $saved = eval {decode_json(<$fh>)};
        close $fh;
        die "invalid policy recipient state\n" if $@ || ref($saved) ne 'HASH'
            || ($saved->{schema} // '') ne 'anas.llng-policy-recipients/v1'
            || ref($saved->{records}) ne 'HASH';
        $records = $saved->{records};
        for my $key (keys %$records) {
            my $record = $records->{$key};
            die "invalid policy recipient record\n" unless ref($record) eq 'HASH'
                && ($record->{anchor} // '') =~ /\A[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\z/i
                && length($record->{client} // '') && length($record->{client}) <= 256
                && $key eq $self->key($record->{anchor}, $record->{client})
                && ($record->{version} // '') =~ /\A[1-9][0-9]*\z/
                && ref($record->{state}) eq 'HASH'
                && ($record->{state}->{allowed} // '') =~ /\A[01]\z/
                && ($record->{state}->{admin} // '') =~ /\A[01]\z/;
        }
    }
    if ($change && $change->($records)) {
        Anas::LLNG::DirectoryJournal->save($path,
            {schema => 'anas.llng-policy-recipients/v1', records => $records});
    }
    return $records;
}

sub records { $_[0]->transaction() }

sub state {
    my ($class, $portal, $directory, $rp, $profile, $admin, $req) = @_;
    my $options = $portal->conf->{oidcRPMetaDataOptions}->{$rp};
    die "policy client unavailable\n" unless $options;
    my $rule = $portal->buildRule($options->{oidcRPMetaDataOptionsRule}, 'directory policy admission');
    die "invalid policy admission rule\n" unless $rule;
    my $allowed = $directory->enabled($profile) && $rule->($req, $profile);
    my @sources = map {(split /;/, $_)[0]}
        values %{$portal->conf->{oidcRPMetaDataExportedVars}->{$rp} // {}};
    return {allowed => $allowed ? 1 : 0,
        admin => $allowed && (grep {$_ eq 'groups' || $_ eq 'anasRole'} @sources)
            && $profile->{hGroups}->{$admin // ''} ? 1 : 0};
}

sub register {
    my ($self, $anchor, $client, $state) = @_;
    die "invalid policy recipient identity\n" unless defined($anchor)
        && $anchor =~ /\A[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\z/i
        && defined($client) && length($client) && length($client) <= 256;
    my $key = $self->key($anchor, $client);
    $self->transaction(sub {
        my ($records) = @_;
        # A later login must not hide a transition awaiting directory delivery.
        return 0 if $records->{$key};
        $records->{$key} = {anchor => $anchor, client => $client,
            version => 1, state => {allowed => $state->{allowed} ? 1 : 0,
                admin => $state->{admin} ? 1 : 0}};
        return 1;
    });
}

sub advance {
    my ($self, $key, $version, $state) = @_;
    $self->transaction(sub {
        my ($records) = @_;
        my $record = $records->{$key};
        die "policy recipient disappeared\n" unless $record;
        return 0 if $record->{version} > $version; # Durable retry after commit.
        die "policy recipient version changed\n" unless $record->{version} == $version;
        $record->{state} = {allowed => $state->{allowed} ? 1 : 0,
            admin => $state->{admin} ? 1 : 0};
        $record->{version}++;
        return 1;
    });
}

1;
