<script setup lang="ts">
const config = useRuntimeConfig()
const canonicalUrl = absoluteSiteUrl(config.public.siteUrl, '/confidentialite')

useSeoMeta({
  title: 'Confidentialité - MesSeances',
  description:
    'Découvrez les traitements de MesSeances : préférences locales, comptes personnels lorsqu’ils sont disponibles, journaux techniques et mesure d’audience.',
  robots: 'index,follow',
})
useHead({ link: [{ rel: 'canonical', href: canonicalUrl }] })
</script>

<template>
  <LegalPageLayout eyebrow="Données personnelles" title="Confidentialité">
    <section class="legal-section" aria-labelledby="controller-heading">
      <h2 id="controller-heading">Responsable du traitement</h2>
      <dl class="legal-list">
        <div>
          <dt>Identité</dt>
          <dd>Mathis Verstrepen</dd>
        </div>
        <div>
          <dt>Contact pour les données personnelles</dt>
          <dd>
            <a href="mailto:contact@messeances.fr">contact@messeances.fr</a>
          </dd>
        </div>
      </dl>
    </section>

    <section class="legal-section" aria-labelledby="data-heading">
      <h2 id="data-heading">Données et mécanismes utilisés</h2>

      <h3>Préférences de cinémas</h3>
      <p>
        Sans connexion à un compte terminé, le navigateur conserve les
        identifiants des cinémas choisis dans le stockage local, sous la clé
        <code>messeances.favoriteTheaterIds.v1</code>. Cette sélection locale
        reste distincte de celle du compte. Les identifiants peuvent être
        transmis à l’API MesSeances comme filtres pour personnaliser les séances
        affichées ; ils ne servent pas à créer un compte.
      </p>
      <p>
        Lorsque les comptes sont disponibles et que vous êtes connecté à un
        compte terminé, les identifiants des cinémas sélectionnés sont
        enregistrés sur le serveur et associés à ce compte. Ce sont des données
        personnelles. La sélection du compte prévaut sur celle de chaque
        appareil, sans remplacer la sélection locale du navigateur.
      </p>
      <p>
        Si le compte n’a encore aucune sélection enregistrée, les cinémas encore
        disponibles dans le catalogue parmi votre sélection locale enregistrée
        sont importés une seule fois dans le compte. Sans sélection locale
        enregistrée valide, les cinémas proposés par défaut restent provisoires
        : aucun import n’a lieu et le compte attend un enregistrement explicite
        depuis la page <NuxtLink to="/cinemas">Cinémas</NuxtLink>.
      </p>
      <p>
        Sur les autres appareils connectés au même compte, la sélection est
        récupérée au retour sur le site, à l’actualisation, lorsque la page
        redevient active ou lorsque la connexion réseau revient. Les onglets du
        même navigateur sont également avertis des changements. Il ne s’agit pas
        d’une synchronisation instantanée entre appareils. En cas de
        modifications concurrentes, la sélection déjà enregistrée est affichée
        et les changements non enregistrés doivent être réappliqués.
      </p>
      <p>
        La sélection peut être modifiée depuis la page
        <NuxtLink to="/cinemas">Cinémas</NuxtLink>. La déconnexion ou la
        suppression du compte ne supprime pas la sélection locale du navigateur.
        L’effacement des données du site dans le navigateur supprime cette
        sélection locale, sans supprimer celle du compte. Sans sélection
        enregistrée applicable, les cinémas par défaut sont proposés à nouveau.
      </p>

      <h3>Cinémas suivis et activité privée</h3>
      <p>
        Les cinémas suivis sont les cinémas sélectionnés de votre compte, sauf
        ceux dont vous masquez l’activité. La liste des cinémas masqués est
        associée à votre compte sur le serveur ; masquer un cinéma ne le retire
        pas de votre sélection et ne change pas vos alertes. L’activité regroupe
        les événements publics déjà conservés, sans reconstituer les
        programmations antérieures. Ces listes et ce regroupement restent
        privés, sans stockage local ou de session, sans partage dans les liens
        et sans mesure d’audience. Ils sont actualisés au retour sur le site et
        lors des changements signalés par les autres onglets, sans
        synchronisation instantanée entre appareils. La déconnexion retire ces
        données de la mémoire du navigateur ; la suppression du compte efface la
        sélection et les cinémas masqués sur le serveur, sans supprimer le
        journal public des cinémas. Les sauvegardes restent soumises à leur
        politique de conservation.
      </p>

      <h3>Watchlist privée et fiches de films publiques</h3>
      <p>
        Les films de votre watchlist, leur date d’ajout, vos tags et leurs
        associations sont liés à votre compte sur le serveur. Cette liste reste
        privée, sans stockage local ou de session, sans partage dans les liens
        de recherche et sans transmission à la mesure d’audience. Elle est
        actualisée au retour sur le site et lors des changements signalés par
        les autres onglets. La suppression du compte efface cette liste et ses
        tags. Supprimer un tag retire ses associations, sans supprimer les
        films.
      </p>
      <p>
        La recherche peut interroger TMDB via notre serveur, sans transmettre
        votre identité de compte. Ajouter un film externe crée immédiatement sa
        fiche publique à partir des métadonnées TMDB, même sans séance. Cette
        fiche ne mentionne pas votre compte et reste publique après le retrait
        de votre watchlist ou la suppression de votre compte.
      </p>

      <h3>Planning personnel</h3>
      <p>
        Les séances ajoutées à votre planning sont copiées depuis la
        programmation publiée (film, cinéma, horaires, version, salle et lien de
        réservation) et liées à votre compte sur le serveur, avec leur date
        d’ajout. Les heures que vous banalisez (libellé, horaires et jours ou
        date) et la vue affichée par défaut y sont également enregistrées. Ce
        planning reste privé, sans stockage local ou de session, sans partage
        dans les liens et sans transmission à la mesure d’audience. Il est
        actualisé au retour sur le site et lors des changements signalés par les
        autres onglets. Les séances passées restent dans le planning jusqu’à
        leur retrait ; la suppression du compte efface le planning et les heures
        banalisées.
      </p>

      <h3>Géolocalisation et carte interactive</h3>
      <p>
        La géolocalisation ne démarre qu’après un clic sur un bouton
        <strong>Utiliser ma position</strong>
        ou
        <strong>Autour de moi</strong>
        et l’autorisation explicite accordée dans le navigateur. L’API de
        géolocalisation du navigateur fournit alors la latitude, la longitude et
        une estimation de la précision. La première demande n’exige pas de haute
        précision ; si l’appareil ne répond pas à temps ou ne trouve pas de
        position, une seule nouvelle demande de haute précision (par exemple
        GPS) est faite. Chaque demande peut réutiliser une position mise en
        cache datant d’au plus 10 minutes.
      </p>
      <p>
        La position et sa précision restent uniquement en mémoire dans la page,
        afin de calculer localement les cinémas proches et d’afficher la
        position sur la carte. MesSeances ne les transmet pas à son API et ne
        les enregistre ni dans un cookie, ni dans le stockage local ou de
        session, ni dans l’URL. Lorsque la mesure d’audience est configurée,
        seule l’issue de chaque recherche de position est mesurée, sous forme de
        catégories fixes et sans coordonnées (voir « Mesure d’audience Umami »).
      </p>
      <p>
        Sur les pages des films, le Planning et Trouver une séance, lorsqu’aucun
        cinéma n’est choisi,
        <strong>Autour de moi</strong>
        sélectionne localement les cinémas situés à moins de 50 km, 100 au plus,
        du plus proche au plus loin. Seuls leurs identifiants sont envoyés à
        l’API pour obtenir leurs séances, comme pour une sélection de cinémas,
        sans être enregistrés. Sur les pages des films et le Planning, ils ne
        figurent pas dans l’URL ; sur Trouver une séance, ils sont cochés dans
        la liste des cinémas, selon le rayon choisi, et figurent comme toute
        sélection de cinémas dans l’URL de la recherche lancée. La position
        reste en mémoire dans l’onglet pour conserver ce mode sur ces pages,
        jusqu’au clic sur
        <strong>Toute la France</strong>
        ou au rechargement de l’onglet.
      </p>
      <p>
        Lorsque la carte est affichée, le navigateur demande automatiquement à
        OpenFreeMap le style et les ressources cartographiques nécessaires. Ces
        requêtes peuvent communiquer les données techniques usuelles du
        navigateur, notamment l’adresse IP et les en-têtes, ainsi que la zone de
        carte demandée. Le style OpenFreeMap peut sélectionner dynamiquement les
        services chargés de fournir les tuiles, glyphes et sprites. À l’inverse,
        la latitude et la longitude ne sont transmises à OpenStreetMap par le
        lien vers la position que si l’utilisateur choisit explicitement
        d’ouvrir ce lien.
      </p>

      <h3>Comptes personnels</h3>
      <p>
        Lorsque la fonctionnalité est disponible, vous pouvez créer un compte
        privé par email et mot de passe ou avec Google. Les traitements décrits
        ci-dessous s’appliquent si vous utilisez ces fonctionnalités ; cette
        notice n’annonce pas leur activation en production.
      </p>
      <p>
        Les données utilisées sont l’email du compte, sa vérification, un nom
        d’utilisateur unique et définitif, une empreinte sécurisée du mot de
        passe lorsqu’il existe, ainsi que les informations nécessaires aux
        sessions et à la prévention des abus. Pour Google, un identifiant de
        liaison et l’email communiqué par Google sont conservés séparément de
        l’email du compte. Une photo privée peut être ajoutée dans les
        paramètres. Aucun nom n’est importé depuis Google. Il n’y a ni profil
        public ni annuaire. Les identifiants des cinémas sélectionnés sont
        également associés au compte terminé pour retrouver cette sélection sur
        les appareils connectés, selon les modalités décrites ci-dessus.
      </p>
      <p>
        Google est sollicité avec les permissions d’identité, d’email et de
        profil. Après une inscription, une connexion ou une association réussie,
        le serveur peut récupérer la photo communiquée par Google si aucune
        photo n’a été ajoutée ou explicitement supprimée. Cet import facultatif
        ne remplace jamais une photo existante ; son échec n’empêche pas la
        connexion. Dissocier Google conserve la photo déjà importée.
      </p>
      <p>
        Les photos JPEG, PNG ou WebP non animées de 5 Mio maximum sont
        vérifiées, orientées automatiquement lorsque les métadonnées le
        permettent, recadrées au centre et redimensionnées en WebP de 256 × 256
        pixels, avec une compression avec perte de qualité 80. Seule cette copie
        sans métadonnées est conservée dans un espace privé du serveur ; la base
        contient son chemin, pas l’image. L’original et l’adresse de la photo
        Google ne sont pas conservés. L’aperçu est livré par MesSeances à la
        session du propriétaire, uniquement dans les paramètres, sans chargement
        de photo Google par le navigateur, stockage local ou disponibilité hors
        ligne.
      </p>
      <p>
        Une connexion Google ouvre le service Google uniquement à votre demande.
        Amazon SES assure l’envoi des emails de vérification, de récupération et
        de sécurité, avec SNS et SQS pour traiter les échecs de livraison et
        plaintes. L’accès à Google et à l’email actuel du compte est nécessaire
        pour les changements sensibles sans mot de passe ; aucun contournement
        manuel de ces preuves n’est proposé.
      </p>
      <p>
        Les cookies nécessaires au compte sont distincts du cookie
        d’administration et détaillés dans le résumé des traceurs ci-dessous.
        Les liens de vérification et les secrets saisis restent en mémoire dans
        les pages concernées, sans stockage local ou de session. Aucune mesure
        d’audience n’est envoyée depuis ces pages. Le traceur chargé sur une
        page publique peut rester présent pendant la navigation, sans constituer
        une isolation du code tiers. Ces pages ne sont pas disponibles hors
        ligne.
      </p>

      <h3 id="contact-form-heading">Formulaire de contact</h3>
      <p>
        La page <NuxtLink to="/contact">Contact</NuxtLink> transmet votre
        adresse email et votre message par email à l’éditeur. MesSeances ne les
        enregistre ni dans sa base de données, ni dans ses journaux, ni dans la
        mesure d’audience. Pour limiter les abus, votre adresse IP sert à
        compter les envois récents, uniquement en mémoire.
      </p>

      <h3>Session d’administration</h3>
      <p>
        L’espace réservé à l’administration utilise le cookie
        <code>messeances_admin_session</code>
        après authentification. Ce cookie est limité aux routes d’administration
        de l’API, marqué
        <code>HttpOnly</code>
        et <code>SameSite=Strict</code>, et expire après 12 heures. Il est
        nécessaire au maintien et à la sécurisation de la session
        d’administration.
      </p>

      <h3>Mesure d’audience Umami</h3>
      <p>
        Lorsqu’elle est configurée, une instance Umami auto-hébergée mesure les
        visites des pages publiques autorisées, sans cookie ni suivi entre
        sites. Le suivi automatique est désactivé : seules ces visites et les
        événements d’origine de la visite, de localisation, de réservation, de
        détail d’une séance, de choix de date, de recherche de séance, de
        filtres du catalogue, de sélection des cinémas, d’invitation à choisir
        ses cinémas, de chargement, d’invitation à se connecter et de partage
        décrits ci-dessous sont transmis, sans autre événement personnalisé,
        mesure automatique des performances des pages, tag ni identification des
        utilisateurs. Les pages de connexion, de compte, de confirmation et
        d’administration ne transmettent aucune mesure.
      </p>
      <p>
        Les visites transmises contiennent l’identifiant du site, le nom d’hôte,
        le chemin public sans requête ni fragment, un titre fixe, les dimensions
        de l’écran et la langue du navigateur. Le référent est limité au chemin
        public précédent ou au domaine externe d’arrivée ; aucun chemin privé,
        identifiant de clic ou paramètre UTM reçu n’est transmis. Umami peut en
        déduire le navigateur, le système d’exploitation, le type d’appareil et
        la localisation approximative à partir de la requête réseau, avec des
        identifiants techniques de session et des horodatages. L’adresse IP sert
        à déterminer la localisation, mais n’est pas enregistrée.
      </p>
      <p>
        Lorsqu’une visite commence sur une page publique depuis un lien partagé,
        un lien portant des paramètres de campagne (UTM) ou une application
        Android, un événement « arrivee » est transmis une fois, afin de savoir
        quels partages et quelles publications sont utiles. Il contient
        uniquement la source (lien partagé, X, Facebook, Instagram, Threads,
        Google, ChatGPT, Perplexity, Qwant ou autre), le moyen (lien ou
        application), le type de page et, pour les liens de nos publications sur
        les réseaux sociaux, le nom de la campagne inscrit dans le lien (par
        exemple « duel »), commun à tous ses visiteurs. Ce nom est limité à
        quelques mots courts ; une source inconnue ou un nom d’un autre format
        devient « autre » et n’est jamais transmis. Les paramètres de campagne
        sont ensuite retirés de l’adresse affichée. Cet événement porte les
        mêmes données techniques qu’une visite, avec le chemin public de la page
        d’arrivée et sans référent, et suit la même durée de conservation.
      </p>
      <p>
        Sur la page Cinémas, les pages des films, le Planning et Trouver une
        séance, chaque recherche de votre position transmet un événement «
        localisation », afin de détecter les difficultés de localisation selon
        les appareils. Il contient uniquement des catégories fixes : le résultat
        (position obtenue, refus, délai dépassé, position indisponible,
        navigateur incompatible ou recherche abandonnée), l’étape de la demande
        (sans ou avec haute précision), une tranche de durée, une tranche de
        précision lorsque la position est obtenue, et l’emplacement du bouton
        utilisé (page Cinémas, fenêtre de choix des cinémas, page d’un film,
        Planning ou Trouver une séance). La latitude, la longitude et la
        précision exacte ne sont jamais transmises. Cet événement porte les
        mêmes données techniques qu’une visite, avec le chemin fixe
        <code>/cinemas</code>
        quel que soit le bouton utilisé et sans référent, et suit la même durée
        de conservation.
      </p>
      <p>
        Sur les pages publiques, chaque ouverture d’un lien de réservation ou du
        site d’un cinéma depuis une séance transmet un événement « reservation
        », afin de mesurer quelles pages et quelles enseignes mènent à une
        réservation. Il contient uniquement des catégories fixes : l’enseigne ou
        le fournisseur de billetterie, le type de lien (réservation ou site du
        cinéma), le type de page (accueil, film, cinéma, ville, Trouver une
        séance, Planning ou autre) et une tranche de délai avant la séance
        (moins d’une heure, une à trois heures, plus tard dans la journée, le
        lendemain, dans les six jours ou au-delà). Ni la séance, ni le cinéma,
        ni l’horaire exact, ni l’adresse de réservation ne sont transmis, et la
        suite de la réservation sur le site de destination n’est pas mesurée.
        Cet événement porte les mêmes données techniques qu’une visite, avec le
        chemin public de la page où le lien a été ouvert et sans référent, et
        suit la même durée de conservation. Une ouverture depuis une page
        privée, comme le planning personnel, n’est pas transmise.
      </p>
      <p>
        Sur les pages publiques, chaque ouverture du détail d’une séance
        transmet un événement « detail_seance », afin de savoir combien
        d’ouvertures mènent à une réservation. Il contient uniquement les mêmes
        catégories que l’événement « reservation » : l’enseigne, le type de lien
        proposé (réservation, site du cinéma ou aucun), le type de page et la
        tranche de délai avant la séance. Il porte les mêmes données techniques
        et suit la même durée de conservation. Les séances de votre planning
        personnel ne sont pas mesurées par cet événement.
      </p>
      <p>
        Sur les pages publiques, chaque changement de date dans la barre des
        dates de séances transmet un événement « date_seances », afin de savoir
        jusqu’à quand les séances sont consultées. Il contient uniquement
        l’écart avec aujourd’hui par tranche (aujourd’hui, demain, après-demain,
        dans les six jours, dans les deux semaines ou au-delà), le moyen utilisé
        (onglet, calendrier ou clavier) et le type de page, jamais la date
        choisie.
      </p>
      <p>
        Sur Trouver une séance, chaque recherche aboutie ou en échec transmet un
        événement « recherche », afin de repérer les recherches sans résultat et
        les options réellement utilisées. Il contient uniquement des catégories
        fixes : une tranche du nombre de séances trouvées (ou l’échec), une
        tranche du nombre de cinémas ou l’indication de tous les cinémas,
        l’usage d’Autour de moi, l’écart de date par tranche, le moment de début
        du créneau (matin, après-midi, soir ou nuit) et sa durée par tranche, la
        langue et le format demandés, les options « Inclure les publicités » et
        « Autoriser le chevauchement des séances », et si la recherche a été
        lancée depuis le formulaire ou ouverte depuis un lien. Ni les cinémas,
        ni la date, ni les horaires exacts ne sont transmis.
      </p>
      <p>
        Sur la page Films, chaque changement de recherche, de filtres ou de tri
        transmet un événement « filtres_films » : si une recherche par titre est
        utilisée (jamais son texte), le nombre de genres par tranche (jamais
        lesquels), l’usage d’un filtre de réalisateur (jamais lequel), la durée
        et la période choisies par catégorie, le type de séances spéciales, la
        portée des cinémas, le tri et une tranche du nombre de films trouvés. Le
        simple changement de page des résultats n’est pas mesuré.
      </p>
      <p>
        Ces trois événements portent les mêmes données techniques qu’une visite,
        avec le chemin public de la page concernée et sans référent, suivent la
        même durée de conservation et ne sont jamais transmis depuis une page
        privée.
      </p>
      <p>
        Sur la page Cinémas ou la page d’un cinéma, chaque ajout ou retrait
        enregistré dans « Mes cinémas » transmet un événement «
        selection_cinemas » : l’action, le moyen utilisé (liste, carte, fenêtre
        de choix ou page du cinéma), ce que la liste affichait (tous les
        cinémas, une recherche, des filtres, un lieu, les cinémas autour de
        vous) ou l’étape de la fenêtre (ville, autour de vous, gestion de la
        sélection), une tranche du nombre de cinémas concernés et une tranche de
        la taille de la sélection obtenue. Les cinémas eux-mêmes ne sont jamais
        transmis.
      </p>
      <p>
        L’invitation « Choisissez vos cinémas » transmet un événement «
        bandeau_cinemas » lors de son premier affichage après chaque chargement
        du site, d’un clic sur « Choisir » ou de sa fermeture, avec le type de
        page.
      </p>
      <p>
        Lorsqu’une lecture des données publiques (films, séances, cinémas,
        villes, planning, recherche ou statistiques) échoue ou prend au moins
        trois secondes, un événement « chargement » est transmis, afin de
        détecter les lenteurs et les pannes vues par les visiteurs. Il contient
        uniquement la catégorie de données, le résultat (lent, introuvable, trop
        de requêtes, erreur de la requête, erreur du serveur, erreur réseau ou
        appareil hors ligne), une tranche de durée et le type de page. Ni
        l’adresse de la requête, ni ses paramètres, ni la réponse ne sont
        transmis ; les requêtes de compte et d’administration ne sont jamais
        mesurées. Une requête lancée depuis une page privée n’est pas transmise.
      </p>
      <p>
        Ces trois derniers événements portent les mêmes données techniques
        qu’une visite, avec le chemin public de la page concernée (pour un
        chargement, la page où la requête a commencé) et sans référent, et
        suivent la même durée de conservation.
      </p>
      <p>
        Lorsqu’un visiteur non connecté utilise une fonction réservée aux
        comptes (ajout à la watchlist, film vu, ajout au planning) ou le lien de
        compte de l’en-tête, et qu’il est donc invité à se connecter, un
        événement « incitation_compte » est transmis avec cette fonction et le
        type de page, afin de savoir quelles fonctions donnent envie de créer un
        compte. Il n’est jamais transmis pour un visiteur connecté, et la suite
        de la connexion ou de l’inscription n’est pas mesurée.
      </p>
      <p>
        Le bouton de partage transmet un événement « partage » à son ouverture,
        à la copie réussie ou échouée du lien et lorsque le lien n’a pas pu être
        préparé, avec le type de page. Le lien lui-même et la sélection de
        cinémas partagée ne sont jamais transmis.
      </p>
      <p>
        Ces deux événements portent les mêmes données techniques qu’une visite,
        avec le chemin public de la page concernée et sans référent, suivent la
        même durée de conservation et ne sont jamais transmis depuis une page
        privée.
      </p>

      <h3>Journaux techniques</h3>
      <p>
        Les journaux applicatifs de MesSeances enregistrent un horodatage, un
        niveau de gravité, un composant et un événement prédéfini. Pour une
        requête HTTP, ils contiennent la méthode normalisée, le motif de route
        plutôt que l’URL complète ou sa chaîne de requête, le statut de la
        réponse et la durée de traitement. Une erreur applicative est limitée à
        un code générique.
      </p>
      <p>
        Les opérations de mise à jour des séances et de synchronisation peuvent
        aussi enregistrer l’étape, le résultat ou le motif, la durée et des
        compteurs agrégés. En cas d’échec d’un fournisseur, le diagnostic est
        limité à la catégorie d’échec, l’opération, le statut HTTP, le numéro de
        tentative et la limite de tentatives.
      </p>
      <p>
        Ces journaux applicatifs excluent l’adresse IP du visiteur, l’agent
        utilisateur, l’URL complète et sa chaîne de requête, les corps des
        requêtes et réponses, les identifiants de connexion, mots de passe et
        jetons, les détails des proxys, ainsi que la valeur d’une panique
        récupérée et sa pile d’appels.
      </p>
      <p>
        Le serveur web placé devant le site et l’API (reverse proxy) tient un
        journal d’accès distinct. Pour chaque requête, il enregistre l’adresse
        IP complète, la date et l’heure, la méthode, l’adresse demandée avec ses
        éventuels paramètres, le statut, la taille et la durée de la réponse, la
        page d’origine indiquée par le navigateur et l’agent utilisateur. Il
        n’enregistre ni les cookies ni le corps des requêtes et réponses. Son
        journal d’erreurs peut aussi contenir l’adresse IP et l’adresse demandée
        lors d’un incident. Ces journaux servent à sécuriser le service, à
        repérer les usages abusifs, à diagnostiquer les incidents et à suivre
        l’utilisation de l’API publique par des applications tierces. Ils ne
        servent ni à la publicité ni au profilage des visiteurs.
      </p>
      <p>
        Ils servent aussi à retirer les robots de la mesure d’audience. Chaque
        nuit, les visites terminées sont rapprochées de ces journaux pour
        connaître l’opérateur réseau dont elles proviennent, à partir d’une
        table publique consultée sur notre serveur. Une visite sans aucune
        action, venue d’un réseau qui n’est pas celui d’un opérateur grand
        public, peut alors être supprimée des statistiques. Aucune adresse IP
        n’est ajoutée à la mesure d’audience ni transmise à un tiers. Les
        visites supprimées sont archivées sans adresse IP pendant 90 jours au
        maximum, pour corriger une erreur.
      </p>

      <h3>Affiches et images distantes</h3>
      <p>
        Les affiches et arrière-plans peuvent être chargés directement depuis
        les domaines de TMDB (<code>image.tmdb.org</code>), UGC, Kinepolis (<code
          >cdn.kinepolis.fr</code
        >), Pathé et ACSTA pour certaines images CGR. Lors de ce chargement, le
        fournisseur distant reçoit nécessairement la requête technique du
        navigateur, notamment l’adresse IP et les en-têtes transmis par
        celui-ci.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="purposes-heading">
      <h2 id="purposes-heading">Finalités et bases légales</h2>
      <ul>
        <li>
          <strong>Fournir le compte et la connexion demandés :</strong>
          créer et gérer le compte privé, vérifier l’adresse email, maintenir la
          session et permettre l’authentification par mot de passe ou Google.
          Ces traitements reposent sur l’exécution du contrat de service,
          conformément à l’article 6, paragraphe 1, point b), du RGPD.
        </li>
        <li>
          <strong>Envoyer les emails transactionnels du compte :</strong>
          transmettre les liens de vérification, de récupération et de
          confirmation des changements demandés, ainsi que les notifications de
          sécurité nécessaires au service. Ces envois reposent sur l’exécution
          du contrat de service, conformément à l’article 6, paragraphe 1, point
          b), du RGPD, et ne sont pas des messages publicitaires.
        </li>
        <li>
          <strong>Répondre aux messages de contact :</strong>
          recevoir votre message et vous répondre. Ce traitement repose sur
          l’intérêt légitime de l’éditeur à répondre aux personnes qui lui
          écrivent, conformément à l’article 6, paragraphe 1, point f), du RGPD.
        </li>
        <li>
          <strong>Afficher une photo privée facultative :</strong>
          traiter la photo téléversée ou importée lors de l’utilisation de
          Google pour personnaliser les paramètres du compte. Cette
          fonctionnalité facultative repose sur l’exécution du contrat de
          service pour la personnalisation demandée, conformément à l’article 6,
          paragraphe 1, point b), du RGPD. Le compte reste utilisable sans
          photo. Les permissions OAuth de Google définissent les informations
          accessibles ; elles ne constituent pas, à elles seules, un
          consentement au sens du RGPD ni une base légale du traitement.
        </li>
        <li>
          <strong>Protéger les comptes et prévenir les abus :</strong>
          limiter les tentatives abusives, bloquer les envois après un échec
          permanent ou une plainte et réserver définitivement les noms
          d’utilisateur supprimés pour empêcher leur réutilisation et prévenir
          l’usurpation. Ces traitements reposent sur l’intérêt légitime de
          l’éditeur à sécuriser le service et protéger ses utilisateurs,
          conformément à l’article 6, paragraphe 1, point f), du RGPD.
        </li>
        <li>
          <strong>Personnaliser les séances :</strong>
          mémoriser et appliquer les cinémas choisis, puis retrouver la
          sélection du compte sur les appareils connectés. Le stockage des
          préférences associées au compte et leur synchronisation reposent sur
          l’exécution du contrat de service pour la personnalisation demandée,
          conformément à l’article 6, paragraphe 1, point b), du RGPD.
          L’écriture et la lecture de la préférence locale, y compris sa lecture
          pour l’import initial, sont exemptées de consentement au titre de l’<a
            href="https://www.legifrance.gouv.fr/loda/article_lc/LEGIARTI000037813978"
            >article 82 de la loi « Informatique et Libertés »</a
          >, car elles sont strictement nécessaires à une fonctionnalité
          expressément demandée. Cette exemption de consentement au stockage
          local ne dispense pas de respecter le RGPD pour les données associées
          au compte. Hors compte, si la transmission des identifiants à l’API
          pour filtrer les résultats constitue un traitement de données
          personnelles, celui-ci repose sur l’intérêt légitime de l’éditeur,
          conformément à l’<a
            href="https://www.cnil.fr/fr/reglement-europeen-protection-donnees/chapitre2#Article6"
            >article 6, paragraphe 1, point f), du RGPD</a
          >, à seule fin de renvoyer les résultats personnalisés expressément
          demandés.
        </li>
        <li>
          <strong>Trouver les cinémas proches et afficher la position :</strong>
          utiliser la position dans le navigateur pour calculer les distances,
          trier les cinémas et placer un repère sur la carte. Le traitement de
          la position repose sur le consentement, conformément à l’<a
            href="https://www.cnil.fr/fr/reglement-europeen-protection-donnees/chapitre2#Article6"
            >article 6, paragraphe 1, point a), du RGPD</a
          >. Ce consentement est exprimé par le clic sur le bouton
          <strong>Utiliser ma position</strong>, sous réserve de l’autorisation
          du navigateur, que celui-ci peut demander ou avoir déjà mémorisée. Il
          peut être retiré pour l’avenir dans les réglages d’autorisation du
          navigateur. Le retour au mode d’affichage par ville cesse
          immédiatement l’utilisation locale de la position et l’efface de la
          page.
        </li>
        <li>
          <strong>Administrer et sécuriser le service :</strong>
          contrôler l’accès à l’espace restreint, prévenir les accès non
          autorisés et les abus, détecter, diagnostiquer puis corriger les
          incidents techniques, et suivre l’utilisation de l’API publique, y
          compris au moyen des journaux d’accès du serveur web. Ces traitements
          reposent sur l’intérêt légitime de l’éditeur à assurer la sécurité, la
          disponibilité et le bon fonctionnement du service, conformément à l’<a
            href="https://www.cnil.fr/fr/reglement-europeen-protection-donnees/chapitre2#Article6"
            >article 6, paragraphe 1, point f), du RGPD</a
          >.
        </li>
        <li>
          <strong>Afficher les contenus demandés :</strong>
          charger auprès des fournisseurs distants les affiches et arrière-plans
          nécessaires à la consultation des films et des séances, ainsi que le
          style et les ressources de la carte lorsque celle-ci est affichée. La
          transmission technique requise repose sur l’intérêt légitime de
          l’éditeur à présenter ces contenus dans le service demandé,
          conformément à l’article 6, paragraphe 1, point f), du RGPD.
        </li>
        <li>
          <strong>Mesurer la fréquentation :</strong>
          produire des statistiques pour comprendre l’usage du site et améliorer
          son contenu. Ces traitements reposent sur l’intérêt légitime de
          l’éditeur au titre de l’article 6, paragraphe 1, point f), du RGPD et,
          pour les opérations relevant de l’article 82, une exemption de
          consentement uniquement si la configuration déployée respecte de
          manière démontrable les
          <a
            href="https://www.cnil.fr/fr/cookies-solutions-pour-les-outils-de-mesure-daudience"
            >critères publiés par la CNIL</a
          >, notamment ceux de son
          <a
            href="https://www.cnil.fr/sites/default/files/2025-07/outil_d_auto-evaluation_mesure_d_audience.pdf"
            >outil d’auto-évaluation 2025</a
          >.
        </li>
      </ul>
    </section>

    <section class="legal-section" aria-labelledby="recipients-heading">
      <h2 id="recipients-heading">Destinataires</h2>
      <p>
        Les données sont destinées à l’éditeur et, strictement dans la mesure
        nécessaire à leurs prestations, aux destinataires suivants :
      </p>
      <ul>
        <li>
          <strong>Hetzner Online GmbH</strong>, qui héberge le site, l’API,
          l’instance Umami auto-hébergée et leurs bases de données sur la même
          infrastructure de production. Umami n’est donc pas fourni comme
          service SaaS par un destinataire distinct ;
        </li>
        <li>
          <strong>Google</strong>, pour l’authentification choisie par
          l’utilisateur et, le cas échéant, l’import de sa photo : Google reçoit
          les données techniques de connexion et d’autorisation, notamment
          l’adresse IP et les en-têtes lors de l’ouverture de son service.
          MesSeances reçoit l’identifiant Google, l’email et les informations de
          vérification, ainsi que l’adresse de la photo lorsqu’elle est fournie.
          Les jetons d’accès du fournisseur ne sont pas conservés ;
        </li>
        <li>
          <strong>Amazon Web Services (AWS)</strong>, pour les emails du compte
          : SES reçoit l’adresse destinataire et le contenu du message, y
          compris les liens de confirmation nécessaires. SNS et SQS transmettent
          et mettent en file les retours de livraison ou de plainte, qui peuvent
          contenir des adresses email, des identifiants de message, des
          horodatages et le motif du retour. SES achemine aussi les messages du
          formulaire de contact, avec l’adresse de leur auteur ;
        </li>
        <li>
          <strong>OVHcloud et Google (Gmail)</strong>, pour les messages envoyés
          à l’adresse de contact ou depuis le formulaire : OVHcloud les redirige
          vers la boîte Gmail de l’éditeur, où ils sont conservés ;
        </li>
        <li>
          <strong>TMDB, UGC, Kinepolis, Pathé et ACSTA</strong>, uniquement
          lorsque le navigateur charge automatiquement une affiche ou une image
          distante : chacun reçoit alors les données techniques de la requête
          nécessaires à la livraison de l’image concernée ;
        </li>
        <li>
          <strong
            >OpenFreeMap et les services cartographiques sélectionnés par son
            style</strong
          >, lorsque la carte est affichée : ils reçoivent automatiquement les
          données techniques nécessaires à la livraison du style et des
          ressources correspondant à la zone demandée ;
        </li>
        <li>
          <strong>OpenStreetMap</strong>, uniquement si l’utilisateur ouvre le
          lien vers sa position : la latitude et la longitude sont alors
          incluses dans l’adresse ouverte.
        </li>
      </ul>
      <p>
        Les données ne sont ni vendues ni transmises à des tiers pour leur
        propre publicité ou prospection commerciale.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="retention-heading">
      <h2 id="retention-heading">Durées de conservation</h2>
      <h3>Comptes personnels</h3>
      <p>
        La photo traitée est conservée jusqu’à son remplacement, sa suppression
        depuis les paramètres ou la suppression du compte. Ces actions retirent
        immédiatement l’accès à l’ancienne photo via le service après
        validation. Le serveur tente ensuite d’effacer le fichier ; en cas
        d’échec, un nettoyage périodique reprend les fichiers devenus inutiles
        après un délai minimal d’une heure. Une panne ou un retard de nettoyage
        peut prolonger leur présence physique. Les copies déjà reçues ne peuvent
        pas être rappelées. La suppression reste effective lors des connexions
        Google suivantes : aucun nouvel import automatique n’est effectué. La
        rétention des sauvegardes et leur effacement restent à valider par
        l’exploitant, sans promesse de suppression immédiate de ces copies.
      </p>
      <p>
        Les comptes incomplets deviennent inaccessibles 7 jours après leur
        création et sont supprimés lors du prochain nettoyage périodique. Les
        comptes terminés sont conservés jusqu’à leur suppression ; aucune purge
        automatique pour inactivité n’est appliquée. Pour un compte terminé, la
        suppression demandée après preuve d’identité est immédiate et
        irréversible dans la base active : compte, moyens de connexion,
        sessions, préférences de cinémas, liens et messages en attente associés
        sont supprimés. Le nom d’utilisateur seul reste réservé indéfiniment,
        sans identifiant de compte, email, identité Google ou date de
        suppression associés, pour empêcher sa réutilisation et l’usurpation.
        Cette réserve ne peut pas être annulée depuis l’interface et ne garantit
        pas l’anonymat du nom d’utilisateur.
      </p>
      <dl class="legal-list">
        <div>
          <dt>Sessions et liens de confirmation</dt>
          <dd>
            Une session expire au plus tard après 30 jours, ou après 7 jours
            d’inactivité. Un lien de vérification d’email est valable au maximum
            24 heures, dans la limite des 7 jours d’une inscription incomplète ;
            un lien de réinitialisation de mot de passe, 30 minutes. Un parcours
            Google OAuth dure au maximum 10 minutes et une autorisation d’action
            sensible, à usage unique, 5 minutes. Les enregistrements expirés
            sont supprimés par nettoyage périodique.
          </dd>
        </div>
        <div>
          <dt>Emails en attente et suivi d’envoi local</dt>
          <dd>
            Le contenu chiffré d’un email en attente est conservé jusqu’à la fin
            de son traitement ou son expiration, au maximum 24 heures, ou moins
            si le lien expire avant. Il est effacé dès l’état final d’envoi,
            d’échec ou d’abandon. Les métadonnées de suivi restantes, sans le
            contenu chiffré, sont supprimées après 7 jours par nettoyage.
          </dd>
        </div>
        <div>
          <dt>Blocage local des envois et quotas anti-abus</dt>
          <dd>
            L’empreinte HMAC de l’adresse et le motif de blocage après échec
            permanent ou plainte expirent 180 jours après le dernier retour
            traité. Les empreintes et compteurs de quotas expirent au plus tard
            48 heures après le début de leur fenêtre. Ces données sont ensuite
            supprimées par nettoyage périodique.
          </dd>
        </div>
      </dl>
      <p>
        Des données de prévention des abus et de non-envoi après plainte ou
        échec peuvent subsister indépendamment du compte. Une empreinte
        d’adresse utilisée pour ces protections reste une donnée personnelle,
        pas une anonymisation. Une panne ou un retard de nettoyage peut différer
        l’effacement physique des données expirées, sans prolonger la validité
        des sessions, liens ou autorisations. Ces limites de l’application ne
        fixent pas les durées de conservation des prestataires ou des
        sauvegardes. Aucune suppression immédiate de ces copies externes n’est
        promise ici.
      </p>
      <dl class="legal-list">
        <div>
          <dt>Préférences locales</dt>
          <dd>
            Jusqu’à leur remplacement par une nouvelle sélection ou l’effacement
            des données du site dans le navigateur. La déconnexion et la
            suppression du compte ne les effacent pas.
          </dd>
        </div>
        <div>
          <dt>Préférences de cinémas du compte</dt>
          <dd>
            Jusqu’à leur remplacement ou la suppression du compte dans la base
            active. La durée de conservation des sauvegardes et leur effacement
            restent à valider par l’exploitant ; aucune suppression immédiate de
            ces copies n’est promise.
          </dd>
        </div>
        <div>
          <dt>Messages de contact</dt>
          <dd>
            Dans la boîte email de l’éditeur, le temps de traiter la demande et
            ses suites. Vous pouvez demander leur suppression à tout moment.
          </dd>
        </div>
        <div>
          <dt>Position du visiteur</dt>
          <dd>
            Uniquement en mémoire jusqu’au retour au mode d’affichage par ville
            ou au départ de la page. MesSeances ne conserve pas cette position.
            Le navigateur peut réutiliser une position mise en cache datant d’au
            plus 10 minutes ; sa conservation effective relève du navigateur.
          </dd>
        </div>
        <div>
          <dt>Session d’administration</dt>
          <dd>12 heures au maximum, ou jusqu’à la déconnexion.</dd>
        </div>
        <div>
          <dt>Journaux techniques</dt>
          <dd>
            Les journaux opérationnels des conteneurs sont acheminés vers
            <code>journald</code>
            sur le VPS dédié ; après installation du paramétrage prévu sur
            l’hôte, leur conservation est limitée à 30 jours au maximum. Les
            diagnostics persistés des synchronisations terminées sont supprimés
            après 30 jours ; les synchronisations en cours sont exclues de cette
            suppression. Les journaux d’accès et d’erreurs du serveur web, qui
            contiennent l’adresse IP, sont conservés sur ce même VPS pendant 30
            jours au maximum, puis supprimés automatiquement.
          </dd>
        </div>
        <div>
          <dt>Données Umami</dt>
          <dd>
            Les données de mesure d’audience sont conservées 25 mois au maximum.
            Une purge automatisée s’exécute immédiatement lors du déploiement,
            puis chaque jour.
          </dd>
        </div>
      </dl>
    </section>

    <section class="legal-section" aria-labelledby="transfers-heading">
      <h2 id="transfers-heading">Transferts hors Union européenne</h2>
      <p>
        Le site, l’API, l’instance Umami auto-hébergée et leurs bases de données
        sont hébergés et stockés dans l’Union européenne, sur un serveur Hetzner
        situé en Finlande. Lorsque le navigateur charge directement des images
        auprès de TMDB, UGC, Kinepolis, Pathé ou ACSTA, ces fournisseurs peuvent
        traiter les requêtes techniques selon leurs propres infrastructures. Il
        en va de même pour les requêtes cartographiques adressées
        automatiquement à OpenFreeMap et aux services sélectionnés dynamiquement
        par son style, ainsi que pour la requête adressée à OpenStreetMap si
        l’utilisateur ouvre le lien vers sa position. MesSeances ne peut donc
        pas garantir l’absence de transfert hors de l’Union européenne pour ces
        requêtes externes.
      </p>
      <p>
        L’authentification et l’import de photo via Google, ainsi que l’envoi
        d’emails et le traitement des retours par AWS SES, SNS et SQS, peuvent
        également impliquer des traitements hors Union européenne. L’hébergement
        de MesSeances dans l’Union européenne ne prouve pas que tous les
        traitements de ces prestataires y restent. Les entités contractantes,
        régions de traitement et garanties de transfert applicables à Google et
        AWS restent à confirmer ; cette notice n’affirme pas qu’un mécanisme
        particulier encadre ces transferts.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="rights-heading">
      <h2 id="rights-heading">Vos droits</h2>
      <p>
        Selon le traitement concerné et les conditions prévues par la
        réglementation, vous pouvez demander l’accès, la rectification ou
        l’effacement de vos données, la limitation du traitement, vous opposer
        au traitement, demander la portabilité des données ou retirer votre
        consentement lorsqu’il constitue la base légale.
      </p>
      <p>
        Pour exercer ces droits, contactez :
        <a href="mailto:contact@messeances.fr">contact@messeances.fr</a>. Une
        preuve d’identité peut être demandée uniquement lorsque cela est
        nécessaire pour vérifier l’identité du demandeur.
      </p>
      <p>
        Vous pouvez également adresser une réclamation à la
        <a
          href="https://www.cnil.fr/fr/plaintes"
          target="_blank"
          rel="noopener noreferrer"
          >Commission nationale de l’informatique et des libertés (CNIL)<span
            class="sr-only"
            >, ouverture dans un nouvel onglet</span
          ></a
        >.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="trackers-heading">
      <h2 id="trackers-heading">Résumé des traceurs et stockages</h2>
      <dl class="legal-list">
        <div>
          <dt>Stockage local « Mes cinémas »</dt>
          <dd>
            Mémorise la sélection locale utilisée hors compte terminé, distincte
            de celle du compte. Une sélection locale enregistrée valide peut
            initialiser un compte sans sélection. Les modifications du compte ne
            remplacent pas ce stockage, conservé jusqu’à remplacement local ou
            effacement dans le navigateur, même après déconnexion ou suppression
            du compte. Il est exempté de consentement dans les conditions
            exposées dans les finalités ci-dessus.
          </dd>
        </div>
        <div>
          <dt>Sélection de cinémas du compte</dt>
          <dd>
            Conservée sur le serveur, associée au compte terminé et synchronisée
            sur les appareils connectés selon les modalités ci-dessus. Elle
            n’est pas recopiée dans le stockage local et reste conservée jusqu’à
            remplacement ou suppression du compte, sous réserve des limites
            relatives aux sauvegardes.
          </dd>
        </div>
        <div>
          <dt>Cookie de session du compte</dt>
          <dd>
            <code>__Host-messeances_session</code>
            en HTTPS : maintient la connexion, pour 30 jours au maximum. La
            session expire après 7 jours d’inactivité ou à la déconnexion.
          </dd>
        </div>
        <div>
          <dt>Cookie de preuve d’inscription</dt>
          <dd>
            <code>__Host-messeances_registration</code>
            en HTTPS : prouve que la confirmation d’email a lieu dans le
            navigateur d’origine de l’inscription. Sa durée maximale est de 7
            jours ; il est effacé après vérification réussie.
          </dd>
        </div>
        <div>
          <dt>Cookie du parcours Google</dt>
          <dd>
            <code>__Host-messeances_google</code>
            en HTTPS : lie le retour de Google au navigateur ayant lancé la
            demande, pour 10 minutes au maximum. Il est effacé au retour de
            Google.
          </dd>
        </div>
        <div>
          <dt>Cookie de session d’administration</dt>
          <dd>
            Présent uniquement après connexion à l’espace restreint, pour une
            durée maximale de 12 heures.
          </dd>
        </div>
        <div>
          <dt>Umami</dt>
          <dd>
            Chargé sur les pages publiques autorisées lorsqu’il est configuré,
            sans cookie ni suivi entre sites. Peut rester présent pendant la
            navigation, mais les pages privées ne transmettent aucune mesure.
          </dd>
        </div>
      </dl>
      <p>
        Les trois cookies du compte sont strictement nécessaires aux opérations
        d’inscription, de connexion et de sécurisation demandées, et ne sont pas
        publicitaires. Ils sont limités au site, marqués <code>Secure</code>,
        <code>HttpOnly</code>
        et <code>SameSite=Lax</code> en HTTPS, donc inaccessibles au JavaScript.
        Leur utilisation ne dépend pas d’un consentement publicitaire.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="updates-heading">
      <h2 id="updates-heading">Mise à jour de la politique</h2>
      <p>
        Dernière mise à jour : 28 décembre 2026. Cette politique sera mise à
        jour si les traitements, prestataires ou obligations applicables
        évoluent.
      </p>
    </section>
  </LegalPageLayout>
</template>
